# sasqc

## Project

sasqc is a command-line tool for SAS programmers.
It scans SAS `.log` files and writes ONE self-contained HTML report.

## Rules

### Language and dependencies
- Write it in Go, using the standard library only.
- Do not add external packages (nothing in `go.mod` beyond the module line and Go version).

### Distribution
- It must run on Windows and Linux as a single executable file.
- Users install nothing else.
- Use `filepath` (not hard-coded `/` or `\`) for paths, and handle both `\r\n` and `\n` line endings.

### Privacy: 100% local
- Never connect to the internet. Do not import `net`, `net/http`, or any network package.
- Never copy log content anywhere except the HTML report the user asked for.
- No telemetry, no update checks, no temp copies of logs.

### Code style: very simple
- Many programmers must be able to understand the code.
- Keep functions short. Use plain, descriptive names.
- Put a comment above every block of code that says what it does.
- When you use a Go function or package for the first time in the code, explain it in a comment
  (example: `// strings.Fields splits a line on spaces and tabs.`).
- Prefer clear code over clever code.

### HTML output
- The report must work offline.
- Put all CSS and JavaScript inline in the HTML file.
- No CDN links, no web fonts, no external images.

### Way of working
- Work part by part.
- After each part: run the tests (`go test ./...` and `go vet ./...`), then stop and wait for the user.
- Do not start the next part until the user says so.
