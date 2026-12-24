from io import BytesIO
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from pr_test_review import (
    IN_REVIEW, STATUS_FIELD, ReviewError, graphql, publish, select_targets, validate_report,
)


HEAD = "a" * 40


def connection(nodes, following=None):
    return {"nodes": nodes, "pageInfo": {"hasNextPage": following is not None, "endCursor": following}}


def board(items, following=None, *, option=IN_REVIEW):
    return {
        "field": {"id": STATUS_FIELD, "options": [{"id": option, "name": "In review"}]},
        "items": connection(items, following),
    }


def item(issue="issue-1", *, status=IN_REVIEW, kind="Issue", visibility="PUBLIC", archived=False):
    return {
        "isArchived": archived,
        "fieldValueByName": {"optionId": status},
        "content": {"__typename": kind, "id": issue, "repository": {"visibility": visibility}},
    }


def pr(number=1, *, draft=False, state="OPEN", repo="mikewesthub/aidlc", head=HEAD):
    return {
        "number": number, "state": state, "isDraft": draft, "headRefOid": head,
        "repository": {"nameWithOwner": repo},
    }


class SelectionTests(unittest.TestCase):
    def test_selects_public_linked_prs_across_pages_only_once(self):
        project = {
            None: board([
                item(), item("other-status", status="other"), item("draft-issue", kind="DraftIssue"),
                item("private-issue", visibility="PRIVATE"), item("archived", archived=True),
            ], "second"),
            "second": board([item("issue-2")]),
        }
        links = {
            ("issue-1", None): connection([pr(), pr(2, draft=True), pr(3, state="CLOSED")], "more"),
            ("issue-1", "more"): connection([pr(4, repo="someone/else"), pr(5)]),
            ("issue-2", None): connection([pr()]),
        }
        self.assertEqual(select_targets(project.__getitem__, lambda issue, cursor: links[issue, cursor]),
                         [{"pr": 1, "head": HEAD}, {"pr": 5, "head": HEAD}])

    def test_empty_board_does_not_query_links(self):
        self.assertEqual(select_targets(lambda _: board([]), None), [])

    def test_fails_closed_on_stale_status_or_broken_pagination(self):
        for project in (board([], option="replaced"), board([], "repeated")):
            with self.subTest(project=project), self.assertRaises(ReviewError):
                select_targets(lambda _: project, None)

    def test_does_not_mix_revisions_when_pr_changes_during_selection(self):
        with self.assertRaises(ReviewError):
            select_targets(lambda _: board([item()]),
                           lambda *_: connection([pr(), pr(head="b" * 40)]))

    def test_graphql_rejects_partial_results_without_exposing_raw_errors(self):
        body = {"data": {"node": board([])}, "errors": [{"message": "private board metadata"}]}
        with patch("pr_test_review.urlopen", return_value=BytesIO(json.dumps(body).encode())):
            with self.assertRaisesRegex(ReviewError, "^GitHub GraphQL lookup failed;"):
                graphql("test-token", "query {}", {})


class ReportTests(unittest.TestCase):
    def setUp(self):
        self.targets = [{"pr": 1, "head": HEAD}]
        self.finding = {"location": "main.go", "case": "Empty input", "assertion": "Return an error"}
        self.review = {"pr": 1, "head": HEAD, "status": "reviewed", "suggestions": [self.finding]}

    def test_accepts_complete_and_explicitly_incomplete_reviews(self):
        unfinished = dict(self.review, status="incomplete", suggestions=[])
        for entry in (self.review, unfinished):
            self.assertEqual(validate_report(self.targets, [entry]), [entry])

    def test_rejects_missing_stale_duplicate_or_out_of_scope_reviews(self):
        for entries in ([], [dict(self.review, head="b" * 40)], [self.review] * 2,
                        [dict(self.review, pr=2)], [dict(self.review, board_id="private")],
                        [dict(self.review, suggestions=[self.finding] * 4)]):
            with self.subTest(entries=entries), self.assertRaises(ReviewError):
                validate_report(self.targets, entries)

    def test_publishes_only_validated_regular_file_and_marks_incomplete(self):
        with tempfile.TemporaryDirectory() as directory:
            folder = Path(directory).resolve()
            source, output, summary = (folder / name for name in ("source", "output", "summary"))
            review = dict(self.review, status="incomplete", suggestions=[])
            source.write_text(json.dumps([review]))
            with patch.dict(os.environ, REVIEW_TARGETS=json.dumps(self.targets),
                            GITHUB_STEP_SUMMARY=str(summary)):
                link = folder / "link"
                link.symlink_to(source)
                with self.assertRaises(OSError):
                    publish(link, output)
                self.assertFalse(output.exists())
                publish(source, output)
            self.assertEqual(json.loads(output.read_text()), [review])
            self.assertIn("0 PR(s); 1 incomplete", summary.read_text())
