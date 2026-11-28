import json
import subprocess
import sys


def main(args):
    process = subprocess.Popen(["go", "test", "-json", *args], stdout=subprocess.PIPE, text=True)
    held = {}
    skipped = []
    idle = []
    for raw in process.stdout:
        try:
            event = json.loads(raw)
        except json.JSONDecodeError:
            print(raw, end="")
            continue
        action = event.get("Action")
        output = event.get("Output", "")
        if action == "build-output":
            print(output, end="")
            continue
        package = event.get("Package", "")
        test = event.get("Test")
        if test is None:
            if action == "output" and output.strip() and not output.startswith(("PASS", "=== ", "testing: warning: no tests to run")):
                print(output, end="")
                if "[no tests to run]" in output:
                    idle.append(package)
            continue
        key = (package, test)
        if action == "output":
            held.setdefault(key, []).append(output)
        elif action in ("pass", "fail", "skip"):
            lines = held.pop(key, [])
            if action != "pass":
                print("".join(lines), end="")
            if action == "skip":
                reason = " ".join(line.strip() for line in lines if not line.startswith(("=== ", "--- ")))
                skipped.append((package, test, reason))
    status = process.wait()
    for lines in held.values():
        print("".join(lines), end="")
    for package, test, reason in skipped:
        print(f"::warning title=Skipped patch test::{package} {test}: {reason or 'no reason given'}")
    for package in idle:
        print(f"::error title=No patch test ran::{package} ran no test for: go test {' '.join(args)}")
    print(f"patch tests: {len(skipped)} skipped, {len(idle)} package(s) ran no test, go test exited {status}")
    if status != 0:
        return status
    return 1 if idle else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
