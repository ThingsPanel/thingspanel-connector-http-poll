"""Report only fixed synthetic fixture stage labels and numerical errors."""
import pathlib, re, sys
allowed = {
    "PASS AirGradient native model and service binding",
    "PASS AirGradient display brightness readback and duplicate fence",
    "PASS AirGradient LED brightness readback and actual platform ACK",
    "CHECK login", "CHECK plugin-info", "CHECK config-built", "CHECK service-access",
    "CHECK discovery", "CHECK model-created", "CHECK model-published", "CHECK snapshot",
    "CHECK config-created", "CHECK config-read", "CHECK config-bound", "CHECK device-bound",
    "PASS actual native model published and WLED synthetic service binding",
    "PASS broker owner-routed exact command, synthetic WLED POST and readback, actual platform success ACK",
    "PASS durable API duplicate command ID and no extra fixture write",
    "PASS real CE WLED brightness command and fixture state changed",
}
for line in pathlib.Path(sys.argv[1]).read_text().splitlines():
    if line in allowed:
        print(line)
        continue
    m = re.fullmatch(r"RuntimeError: (GET|POST|PUT) /api/v[12]/[a-zA-Z0-9_/-]+: (HTTP [0-9]{3}, code (?:None|[0-9]+)|returned code [0-9]+)", line)
    if m:
        print("API error", m.group(1), m.group(2))
        continue
    if re.fullmatch(r"RuntimeError: isolated (?:command|brightness command) (?:failed: (?:failed|device_reported_failure|expired|cancelled)|receipt timed out)", line):
        print(line)
        continue
    if re.fullmatch(r"(?:AssertionError|KeyError|ValueError|TypeError|AttributeError|IndexError)(?::.*)?", line):
        print("Fixture error:", line.split(":",1)[0])
