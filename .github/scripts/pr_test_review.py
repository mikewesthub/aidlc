"""Select eligible PRs and validate the public report from the review workflow."""

import json
import os
from pathlib import Path
import re
import stat
import sys
from urllib.request import Request, urlopen


REPOSITORY = "mikewesthub/aidlc"
PROJECT = "PVT_kwHOAPDnMM4Bw70l"
STATUS_FIELD = "PVTSSF_lAHOAPDnMM4Bw70lzhu2HxE"
IN_REVIEW = "df73e18b"
SHA = re.compile(r"[0-9a-f]{40}\Z")
MAX_REPORT_BYTES = 256 * 1024

PROJECT_QUERY = """
query($id: ID!, $cursor: String) {
  node(id: $id) {
    ... on ProjectV2 {
      field(name: "Status") { ... on ProjectV2SingleSelectField { id options { id name } } }
      items(first: 50, after: $cursor) {
        nodes {
          isArchived
          fieldValueByName(name: "Status") {
            ... on ProjectV2ItemFieldSingleSelectValue { optionId }
          }
          content { __typename ... on Issue { id repository { visibility } } }
        }
        pageInfo { hasNextPage endCursor }
      }
    }
  }
}
"""

LINKS_QUERY = """
query($id: ID!, $cursor: String) {
  node(id: $id) {
    ... on Issue {
      closedByPullRequestsReferences(first: 50, after: $cursor,
          includeClosedPrs: false, userLinkedOnly: false) {
        nodes { number state isDraft headRefOid repository { nameWithOwner } }
        pageInfo { hasNextPage endCursor }
      }
    }
  }
}
"""


class ReviewError(Exception):
    pass


def graphql(token, query, variables):
    request = Request(
        "https://api.github.com/graphql",
        data=json.dumps({"query": query, "variables": variables}).encode(),
        headers={"Authorization": f"Bearer {token}", "Content-Type": "application/json"},
    )
    with urlopen(request, timeout=30) as response:
        body = json.load(response)
    if not isinstance(body, dict) or body.get("errors") or not isinstance(body.get("data"), dict):
        raise ReviewError("GitHub GraphQL lookup failed; verify token access and query availability.")
    return body["data"]["node"]


def pages(fetch):
    cursor = None
    seen = set()
    while True:
        connection = fetch(cursor)
        if not isinstance(connection["nodes"], list):
            raise ReviewError("GitHub did not return a complete page.")
        yield from connection["nodes"]
        page = connection["pageInfo"]
        if page["hasNextPage"] is False:
            return
        cursor = page["endCursor"]
        if page["hasNextPage"] is not True or not cursor or cursor in seen:
            raise ReviewError("GitHub pagination did not advance.")
        seen.add(cursor)


def select_targets(project_page, linked_page):
    def checked_project_page(cursor):
        project = project_page(cursor)
        field = project["field"]
        if field["id"] != STATUS_FIELD or {"id": IN_REVIEW, "name": "In review"} not in field["options"]:
            raise ReviewError("Project Status field or In review option no longer matches configuration.")
        return project["items"]

    issues = set()
    for item in pages(checked_project_page):
        value = item["fieldValueByName"]
        content = item["content"]
        if (not item["isArchived"] and value and value.get("optionId") == IN_REVIEW
                and content and content["__typename"] == "Issue"
                and content["repository"]["visibility"] == "PUBLIC"):
            issues.add(content["id"])

    targets = {}
    for issue in sorted(issues):
        for pr in pages(lambda cursor: linked_page(issue, cursor)):
            if (pr["state"] != "OPEN" or pr["isDraft"]
                    or pr["repository"]["nameWithOwner"].lower() != REPOSITORY):
                continue
            number, sha = pr["number"], pr["headRefOid"]
            if type(number) is not int or number < 1 or not SHA.fullmatch(sha):
                raise ReviewError("GitHub returned an invalid PR identity.")
            if number in targets and targets[number] != sha:
                raise ReviewError("A matching PR changed during selection; rerun the workflow.")
            targets[number] = sha
    return [{"pr": number, "head": sha} for number, sha in sorted(targets.items())]


def select():
    project_token = os.environ.get("PROJECT_TOKEN")
    if not project_token:
        raise ReviewError("Configure PR_TEST_REVIEW_PROJECT_TOKEN with read access to Project #6.")
    repo_token = os.environ["GH_TOKEN"]
    targets = select_targets(
        lambda cursor: graphql(project_token, PROJECT_QUERY, {"id": PROJECT, "cursor": cursor}),
        lambda issue, cursor: graphql(
            repo_token, LINKS_QUERY, {"id": issue, "cursor": cursor}
        )["closedByPullRequestsReferences"],
    )
    with open(os.environ["GITHUB_OUTPUT"], "a") as output:
        print(f"targets={json.dumps(targets, separators=(',', ':'))}", file=output)
    with open(os.environ["GITHUB_STEP_SUMMARY"], "a") as summary:
        if targets:
            print(f"Selected {len(targets)} matching PR(s) for test review.", file=summary)
        else:
            print("No matching PRs; agent review skipped.", file=summary)


def validate_report(targets, report):
    expected = {target["pr"]: target["head"] for target in targets}
    seen = set()
    if not isinstance(report, list):
        raise ReviewError("Report must be a JSON array.")
    for entry in report:
        if not isinstance(entry, dict) or set(entry) != {"pr", "head", "status", "suggestions"}:
            raise ReviewError("A report entry does not match the report schema.")
        number = entry["pr"]
        if (type(number) is not int or number in seen or number not in expected
                or expected[number] != entry["head"]):
            raise ReviewError("Report contains an unexpected, duplicate, or changed PR revision.")
        seen.add(number)
        status, suggestions = entry["status"], entry["suggestions"]
        if (status not in ("reviewed", "incomplete") or not isinstance(suggestions, list)
                or len(suggestions) > 3 or (status == "incomplete" and suggestions)):
            raise ReviewError("Invalid review status or suggestion count.")
        for suggestion in suggestions:
            if not isinstance(suggestion, dict) or set(suggestion) != {"location", "case", "assertion"}:
                raise ReviewError("A test suggestion does not match the report schema.")
            if any(not isinstance(text, str) or not text.strip() or len(text) > 400
                   for text in suggestion.values()):
                raise ReviewError("A suggestion field is empty or too long.")
    if seen != expected.keys():
        raise ReviewError("Report is missing one or more eligible PRs.")
    return sorted(report, key=lambda entry: entry["pr"])


def publish(source, destination):
    # Do not let an agent-controlled path resolve to runner files or special devices.
    source = Path(source)
    directory = os.open(source.parent, os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        fd = os.open(source.name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=directory)
        with os.fdopen(fd, "rb") as report_file:
            info = os.fstat(report_file.fileno())
            if not stat.S_ISREG(info.st_mode) or info.st_nlink != 1:
                raise ReviewError("Report must be a regular file.")
            raw = report_file.read(MAX_REPORT_BYTES + 1)
    finally:
        os.close(directory)
    if len(raw) > MAX_REPORT_BYTES:
        raise ReviewError("Report exceeds the size limit.")
    validated = validate_report(json.loads(os.environ["REVIEW_TARGETS"]), json.loads(raw))
    with Path(destination).open("x", encoding="utf-8") as output:
        json.dump(validated, output, indent=2)
        output.write("\n")
    incomplete = sum(entry["status"] == "incomplete" for entry in validated)
    with open(os.environ["GITHUB_STEP_SUMMARY"], "a") as summary:
        print(f"Reviewed {len(validated) - incomplete} PR(s); {incomplete} incomplete.", file=summary)


if __name__ == "__main__":
    try:
        if sys.argv[1:] == ["select"]:
            select()
        elif len(sys.argv) == 4 and sys.argv[1] == "publish":
            publish(*sys.argv[2:])
        else:
            raise ReviewError("Usage: pr_test_review.py select | publish INPUT OUTPUT")
    except ReviewError as error:
        sys.exit(f"PR test review: {error}")
    except (OSError, ValueError, KeyError, TypeError):
        sys.exit("PR test review: GitHub lookup or report processing failed; no data published.")
