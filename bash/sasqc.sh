#!/usr/bin/env bash
# sasqc.sh - the bash version of sasqc.
#
# It scans SAS .log files for errors, warnings, and risky notes,
# and writes ONE self-contained HTML report.
#
# Usage:
#   sasqc.sh <logfile>      print a summary of one log
#   sasqc.sh <folder>       scan all .log files, write qc_report.html in that folder
#
# SECURITY (why IT can approve this script):
#   - It is plain text: anyone can read every line before running it.
#   - It uses only tools that come with Linux / Git Bash:
#       bash, awk, find, sort, date.
#   - It never connects to the internet (no curl, wget, ssh, nc, /dev/tcp).
#   - It never runs code from the logs, and never uses "eval".
#   - It only READS log files. It writes one file: the HTML report.
#   - No temp files, no telemetry, no update checks, no admin rights.

# ============================================================
# SAFETY SETTINGS
# ============================================================

# set -u stops the script if it uses a variable that was never set
# (protects against typos that could do the wrong thing).
set -u

# LC_ALL=C makes sorting and numbers behave the same on every machine
# (for example, "1.5" always uses a dot, never a comma).
export LC_ALL=C

# Look for the system tools in the standard folders first, so a program
# with the same name in another folder cannot take their place.
export PATH="/usr/bin:/bin:$PATH"

# ============================================================
# RULES TABLE
# To add a new check, add one line to this table.
#
#   SEVERITY|Name|StartsWith|Contains
#
#   SEVERITY:   HIGH, MEDIUM, or LOW
#   Name:       short label
#   StartsWith: the log line must start with this text (exact case)
#   Contains:   the log line must also contain this text
#               (case does not matter; leave empty to skip this check)
#
# Rules are checked from top to bottom. The FIRST rule that
# matches a line wins, so put more specific rules higher up.
# Lines that start with # are ignored.
# ============================================================

# read -r -d '' reads the whole block below (up to EOF) into one variable.
read -r -d '' RULES <<'EOF'
HIGH|Error|ERROR|
MEDIUM|Warning|WARNING|
MEDIUM|MERGE repeats of BY|NOTE:|repeats of BY
MEDIUM|Uninitialized variable|NOTE:|uninitialized
MEDIUM|Invalid data|NOTE:|invalid numeric data
MEDIUM|Invalid data|NOTE:|invalid data for
LOW|Char/numeric conversion|NOTE:|values have been converted
LOW|Missing values generated|NOTE:|missing values were generated
LOW|Zero observations|NOTE:| 0 observations
EOF

# ============================================================
# ERROR EXPLANATIONS
# One line per known ERROR:
#
#   pattern|cause|fix|example
#
#   pattern: text to look for (case does not matter); "*" means "any text here"
#   example: write \n where a new line should start
#
# The first pattern that matches an ERROR line is used.
# ============================================================
read -r -d '' EXPLANATIONS <<'EOF'
ERROR 22-322|SAS expected something else at this point in the code. Most often a semicolon is missing at the end of the previous statement.|Look at the line marked with the underline (___) and the line before it. Add the missing semicolon or fix the misspelled word.|Wrong:  format aestdt date9.\n        run;\nRight:  format aestdt date9.;\n        run;
ERROR 180-322|SAS does not recognise this statement here. The word is misspelled, or the statement is used in the wrong place (for example a DATA step statement inside a PROC).|Check the spelling of the first word of the statement. Check that a previous statement ended with a semicolon, and that the statement belongs in this step.|Wrong:  dta work.a; set work.b; run;\nRight:  data work.a; set work.b; run;
ERROR 200-322|SAS found a word or symbol it does not know, usually because of a typo or a missing semicolon before it.|Look at the underlined word. Fix the spelling, or add the missing semicolon on the line before.|Wrong:  proc sort data=work.a out=work.b nodupkeys;\nRight:  proc sort data=work.a out=work.b nodupkey;
ERROR 76-322|Syntax error: the statement is not written correctly, so SAS ignores the whole statement.|Check the order of options and keywords in the statement against the SAS documentation. Look for missing equal signs or brackets.|Wrong:  proc means data work.a;\nRight:  proc means data=work.a;
ERROR: Variable * not found|The variable does not exist in the input data set. It may be misspelled, dropped earlier, or created in a step that failed.|Run PROC CONTENTS on the input data set to see the real variable names. Fix the spelling or create the variable first.|proc contents data=work.ae; run;\n/* then use the real name, e.g. AEDURN instead of AEDUR */
ERROR: Variable * has been defined as both character and numeric|The same variable is character in one data set and numeric in another, and you are combining them (SET, MERGE) or using it both ways.|Convert one of them before combining: use PUT() to make character, INPUT() to make numeric, and RENAME the original.|data b2; set b(rename=(visitnum=visitc));\n  visitnum = input(visitc, best.);\n  drop visitc;\nrun;
ERROR: Physical file does not exist|The file path in INFILE, FILENAME, or PROC IMPORT points to a file that is not there.|Check the full path and file name, including upper/lower case on Linux. Check that the file was not moved or renamed.|Wrong:  infile "/projects/demo/raw/Claims.csv";\nRight:  infile "/projects/demo/raw/claims.csv";
ERROR: File * does not exist|The SAS data set you are reading does not exist. The name is misspelled, the library points to the wrong folder, or an earlier step that should create it failed.|Check the data set name and the library path. Look earlier in the log for an ERROR in the step that creates this data set.|Wrong:  proc print data=study.aex; run;\nRight:  proc print data=study.ae; run;
ERROR: Libref * is not assigned|The library name (the part before the dot, e.g. STUDY in STUDY.AE) was never assigned with a LIBNAME statement, or the LIBNAME failed.|Add or fix the LIBNAME statement before this step. Check the log for a failed LIBNAME (wrong folder path).|libname study "/projects/demo/data";\nproc print data=study.ae; run;
ERROR: BY variables are not properly sorted|A step with a BY statement (MERGE, SET with BY, PROC with BY) got data that is not sorted by those variables.|Run PROC SORT with the same BY variables, in the same order, before this step.|proc sort data=work.ae; by usubjid aestdtc; run;\ndata x; set work.ae; by usubjid aestdtc; run;
ERROR: The function * is unknown|SAS does not know this function name. It is misspelled, comes from a newer SAS version, or is a user function that was not loaded.|Check the spelling of the function. For user functions, check the OPTIONS CMPLIB= setting.|Wrong:  x = substring(name, 1, 3);\nRight:  x = substr(name, 1, 3);
components that are of different data types|A comparison or WHERE condition mixes character and numeric values, for example a numeric variable compared with text in quotes.|Compare numbers with numbers and text with text. Remove the quotes, or convert the variable with PUT() or INPUT().|Wrong:  where age = "65";\nRight:  where age = 65;
Insufficient space in file|The disk where SAS writes the data set (often the WORK library) is full.|Delete WORK data sets you no longer need (PROC DATASETS KILL), keep only needed variables (KEEP=), or ask for more disk space.|proc datasets lib=work nolist;\n  delete big_temp1 big_temp2;\nquit;
A lock is not available|Another user or program has the data set open, so SAS cannot write to it.|Close the data set in other SAS sessions or viewers, then run again. In batch jobs, check that two jobs do not write the same data set.|/* Close the table in the other session, then rerun: */\ndata study.adsl; set work.adsl; run;
ERROR: Errors printed on page|This is a summary line only. It tells you that other ERRORs appeared earlier in the log.|Fix the earlier ERRORs in this log; this line will then go away.|ERROR: Errors printed on pages 1.\n/* look above for the real ERROR lines */
EOF

# ============================================================
# SETTINGS
# ============================================================

# The HTML report written when scanning a folder.
REPORT_FILE_NAME="qc_report.html"

# Exit codes, so batch jobs and scripts can check the result.
EXIT_OK=0       # all passed
EXIT_ERROR=1    # usage or file error
EXIT_PROBLEM=2  # a log failed

# ANSI color codes. Most terminals (Linux, Git Bash, Windows 10+) show these as colors.
# $'...' lets bash understand \033 (the "escape" character).
COLOR_RED=$'\033[31m'
COLOR_GREEN=$'\033[32m'
COLOR_RESET=$'\033[0m'

# The help text shown for wrong arguments.
read -r -d '' USAGE_TEXT <<EOF
Usage:
  sasqc.sh <logfile>              print a summary of one log
  sasqc.sh <folder>               scan all .log files, write $REPORT_FILE_NAME in that folder

Exit codes:
  0  everything passed
  1  wrong arguments, or a file could not be read
  2  a log FAILED
EOF

# ============================================================
# THE LOG SCANNER (written in awk)
#
# awk is a small text-processing language that comes with every
# Linux and Git Bash. It reads a file line by line, very fast.
#
# Input:  one log file on standard input.
# Output: mode "text" = the colored summary for the screen;
#         mode "html" = first line "STATUS PASS" or "STATUS FAIL",
#                       then the report rows (<tbody>) for this log.
# Settings come in environment variables (SASQC_...), never from the log.
# ============================================================
read -r -d '' SCAN_AWK <<'EOF'

# ---------- Start: load the rules and explanations ----------
BEGIN {
  # Colors for the screen summary (\033 is the escape character).
  RED = "\033[31m"; YELLOW = "\033[33m"; CYAN = "\033[36m"
  GREEN = "\033[32m"; BOLD = "\033[1m"; RESET = "\033[0m"

  # Chart layout in pixels.
  CHART_TOP_N = 10; LABEL_AREA = 290; BAR_AREA = 360; VALUE_AREA = 190
  ROW_HEIGHT = 26; REAL_BAR = 10; CPU_BAR = 7

  # Settings passed in by the bash part of the script.
  # ENVIRON reads environment variables.
  mode = ENVIRON["SASQC_MODE"]
  name = ENVIRON["SASQC_NAME"]

  load_rules(ENVIRON["SASQC_RULES"])
  load_explanations(ENVIRON["SASQC_EXPLANATIONS"])
}

# Read the rules table: SEVERITY|Name|StartsWith|Contains
function load_rules(text,   rows, count, i, field) {
  # split cuts text into pieces and returns how many there are.
  count = split(text, rows, "\n")
  rule_count = 0
  for (i = 1; i <= count; i++) {
    # Skip empty lines and comment lines.
    if (rows[i] == "" || substr(rows[i], 1, 1) == "#") continue
    split(rows[i], field, "|")
    rule_count++
    rule_sev[rule_count] = field[1]
    rule_name[rule_count] = field[2]
    rule_start[rule_count] = field[3]
    # tolower makes text lowercase, so "Contains" ignores case.
    rule_contains[rule_count] = tolower(field[4])
  }
}

# Read the explanations table: pattern|cause|fix|example
function load_explanations(text,   rows, count, i, field) {
  count = split(text, rows, "\n")
  help_count = 0
  for (i = 1; i <= count; i++) {
    if (rows[i] == "" || substr(rows[i], 1, 1) == "#") continue
    split(rows[i], field, "|")
    help_count++
    help_pattern[help_count] = tolower(field[1])
    help_cause[help_count] = field[2]
    help_fix[help_count] = field[3]
    # gsub replaces every match; here the two characters \n become a real new line.
    gsub(/\\n/, "\n", field[4])
    help_example[help_count] = field[4]
  }
}

# ---------- Every line: remember it ----------
{
  # sub removes a Windows "\r" at the end of the line, if present.
  sub(/\r$/, "")
  # NR is the number of the current line.
  log_line[NR] = $0
}

# ---------- End: analyze all lines, then print ----------
END {
  line_count = NR
  find_program_lines()
  find_issues()
  find_steps()
  if (mode == "text") print_summary()
  else print_html()
}

# ============================================================
# FINDING ISSUES
# ============================================================

# For every log line, remember the SAS program line number printed most
# recently above it (0 if none yet). SAS copies the program into the log
# with a number on the left, e.g. "13         proc freq data=work.adsl;".
function find_program_lines(   i, current, number) {
  current = 0
  for (i = 1; i <= line_count; i++) {
    number = source_line_number(log_line[i])
    # Program line numbers only go up. A smaller number is a page header.
    if (number > current) current = number
    program_line[i] = current
  }
}

# Return the program line number if the log line is a copy of a program line, else 0.
function source_line_number(line,   digits, rest) {
  # match finds the digits at the start; RLENGTH is how many characters matched.
  if (!match(line, /^[0-9]+/)) return 0
  digits = RLENGTH
  # SAS pads the number with spaces, so a program line has at least two spaces
  # (or nothing) after it. "18452 records created" has one space: not a program line.
  rest = substr(line, digits + 1)
  if (rest != "" && substr(rest, 1, 2) != "  ") return 0
  # Adding 0 turns the text into a number.
  return substr(line, 1, digits) + 0
}

# Check every line against the rules table and count the findings.
function find_issues(   i, r) {
  finding_count = 0; errors = 0; warnings = 0; notes = 0; passed = 1
  for (i = 1; i <= line_count; i++) {
    r = match_rule(log_line[i])
    if (r == 0) continue

    # Remember the finding.
    finding_count++
    f_line[finding_count] = i
    f_rule[finding_count] = r
    f_help[finding_count] = 0
    # ERROR lines get a plain-English explanation.
    if (starts_with(log_line[i], "ERROR")) f_help[finding_count] = explain(log_line[i])

    # Count by the kind of log line: ERROR, WARNING, or NOTE.
    if (starts_with(log_line[i], "ERROR")) errors++
    else if (starts_with(log_line[i], "WARNING")) warnings++
    else notes++

    # Any HIGH or MEDIUM finding makes the file FAIL.
    if (rule_sev[r] == "HIGH" || rule_sev[r] == "MEDIUM") passed = 0
  }
}

# Return the number of the first rule that matches the line, or 0.
function match_rule(line,   lower, r) {
  lower = tolower(line)
  for (r = 1; r <= rule_count; r++) {
    if (!starts_with(line, rule_start[r])) continue
    # index returns the position of one text inside another (0 = not found).
    if (rule_contains[r] == "" || index(lower, rule_contains[r]) > 0) return r
  }
  return 0
}

# Return the number of the first explanation whose pattern matches, or 0.
function explain(line,   lower, h) {
  lower = tolower(line)
  for (h = 1; h <= help_count; h++) {
    if (match_pattern(lower, help_pattern[h])) return h
  }
  return 0
}

# Check if the (lowercase) line contains the pattern. A "*" in the pattern
# matches any text: "variable * not found" matches "error: variable aedur not found.".
function match_pattern(lower, pattern,   parts, count, i, position, found) {
  count = split(pattern, parts, "*")
  position = 1
  # Find each part in order, each one after the previous one.
  for (i = 1; i <= count; i++) {
    if (parts[i] == "") continue
    found = index(substr(lower, position), parts[i])
    if (found == 0) return 0
    position += found - 1 + length(parts[i])
  }
  return 1
}

# True when text starts with prefix (exact case).
function starts_with(text, prefix) {
  return substr(text, 1, length(prefix)) == prefix
}

# Remove spaces and tabs at both ends of the text.
function trim(text) {
  sub(/^[ \t]+/, "", text)
  sub(/[ \t]+$/, "", text)
  return text
}

# "line 31 (program line 7)", or "line 31" when the program line is unknown.
function line_label(log_number, program_number) {
  if (program_number == 0) return "line " log_number
  return "line " log_number " (program line " program_number ")"
}

# ============================================================
# STEP TIMES
# ============================================================

# Find every DATA/PROC step and its times, plus the total run time from
# "NOTE: The SAS System used:" (or the sum of the steps if that is missing).
function find_steps(   i, step) {
  step_count = 0; total_sec = 0; total_from_sas = 0
  for (i = 1; i <= line_count; i++) {
    # The end-of-session NOTE gives the total run time.
    if (starts_with(log_line[i], "NOTE: The SAS System used")) {
      read_times(i)
      total_sec = time_real
      total_from_sas = 1
      continue
    }
    # Other "used" NOTEs are DATA or PROC steps.
    step = step_name(log_line[i])
    if (step == "") continue
    read_times(i)
    step_count++
    s_name[step_count] = step
    s_line[step_count] = i
    s_real[step_count] = time_real
    s_cpu[step_count] = time_cpu
  }

  # No end-of-session NOTE (log cut short?): add up the step times instead.
  if (!total_from_sas) {
    for (i = 1; i <= step_count; i++) total_sec += s_real[i]
  }
}

# "DATA" or "PROC xxx" for a step timing NOTE, else "".
#   NOTE: DATA statement used (Total process time):
#   NOTE: PROCEDURE SORT used (Total process time):
function step_name(line,   rest, end) {
  if (starts_with(line, "NOTE: DATA statement used")) return "DATA"
  if (starts_with(line, "NOTE: PROCEDURE ")) {
    rest = substr(line, length("NOTE: PROCEDURE ") + 1)
    end = index(rest, " used")
    if (end > 1) return "PROC " substr(rest, 1, end - 1)
  }
  return ""
}

# Read "real time" and "cpu time" from the (up to 15) lines after line i.
# The results go into time_real and time_cpu.
function read_times(i,   j, text) {
  time_real = 0; time_cpu = 0
  for (j = i + 1; j <= line_count && j <= i + 15; j++) {
    text = trim(log_line[j])
    # A blank line or a new NOTE means the timing block is over.
    if (text == "" || starts_with(text, "NOTE:")) break
    # starts_with (not "contains"), so "user cpu time" is not taken for "cpu time".
    if (starts_with(text, "real time")) time_real = parse_duration(substr(text, 10))
    if (starts_with(text, "cpu time")) time_cpu = parse_duration(substr(text, 9))
  }
}

# Turn a SAS time into seconds:
#   "1.23 seconds" -> 1.23   "1:02.45" -> 62.45   "1:02:03.45" -> 3723.45
function parse_duration(text,   parts, count, i, total) {
  text = trim(text)
  sub(/seconds$/, "", text)
  sub(/second$/, "", text)
  text = trim(text)

  # Cut "1:02:03.45" into "1", "02", "03.45".
  count = split(text, parts, ":")
  if (count == 0 || count > 3) return 0

  # Each part is worth 60 times the part to its right.
  total = 0
  for (i = 1; i <= count; i++) {
    if (parts[i] !~ /^[+-]?([0-9]+[.]?[0-9]*|[.][0-9]+)([eE][+-]?[0-9]+)?$/) return 0
    total = total * 60 + parts[i]
  }
  return total
}

# Turn seconds into short text like "0.39 s" or "2:14.38".
function format_duration(sec,   hours, minutes, seconds) {
  # sprintf builds text from a pattern; %.2f means 2 decimals.
  if (sec < 60) return sprintf("%.2f s", sec)
  # int cuts off the decimals.
  hours = int(int(sec) / 3600)
  minutes = int((int(sec) % 3600) / 60)
  seconds = sec - (hours * 3600 + minutes * 60)
  # %05.2f pads seconds to "03.45" so it always has two digits.
  if (hours > 0) return sprintf("%d:%02d:%05.2f", hours, minutes, seconds)
  return sprintf("%d:%05.2f", minutes, seconds)
}

# Fill top[1..top_count] with the slowest steps (by real time), slowest first.
# Steps with equal times keep their log order.
function find_slowest(   i, j) {
  top_count = 0
  for (i = 1; i <= step_count; i++) {
    # Skip a step that is not slower than the slowest 10 found so far.
    if (top_count == CHART_TOP_N && s_real[top[top_count]] >= s_real[i]) continue
    # Insert step i at the right place in the short sorted list.
    if (top_count < CHART_TOP_N) top_count++
    j = top_count - 1
    while (j >= 1 && s_real[top[j]] < s_real[i]) { top[j + 1] = top[j]; j-- }
    top[j + 1] = i
  }
}

# ============================================================
# SCREEN SUMMARY (mode "text")
# ============================================================

# Print the counts and the list of findings, grouped by severity.
function print_summary(   order, k, i, count, sev) {
  printf "%s\n\n", BOLD "sasqc report: " name RESET

  # Count findings per severity.
  split("HIGH MEDIUM LOW", order, " ")
  for (k = 1; k <= 3; k++) count[order[k]] = 0
  for (i = 1; i <= finding_count; i++) count[rule_sev[f_rule[i]]]++

  # Print the counts, each in its own color.
  for (k = 1; k <= 3; k++) {
    printf "  %s%-6s%s %d\n", color_for(order[k]), order[k], RESET, count[order[k]]
  }
  printf "\n"

  # If nothing was found, say so and stop.
  if (finding_count == 0) { printf "%s\n", GREEN "No issues found." RESET; return }

  # Print HIGH first, then MEDIUM, then LOW.
  for (k = 1; k <= 3; k++) {
    for (i = 1; i <= finding_count; i++) {
      sev = rule_sev[f_rule[i]]
      if (sev == order[k]) print_finding(i)
    }
  }
}

# Print one finding on one line, with cause and fix under a known ERROR.
function print_finding(i,   sev, h) {
  sev = rule_sev[f_rule[i]]
  # %-6s pads text to 6 characters; %-24s pads the line label to 24.
  printf "%s[%-6s]%s %-24s %s\n", color_for(sev), sev, RESET, line_label(f_line[i], program_line[f_line[i]]), log_line[f_line[i]]
  h = f_help[i]
  if (h > 0) {
    printf "         Cause: %s\n", help_cause[h]
    printf "         Fix:   %s\n", help_fix[h]
  }
}

# The screen color for a severity.
function color_for(sev) {
  if (sev == "HIGH") return RED
  if (sev == "MEDIUM") return YELLOW
  if (sev == "LOW") return CYAN
  return RESET
}

# ============================================================
# HTML REPORT ROWS (mode "html")
# ============================================================

# Make text safe for HTML, so log text can never break the page.
function esc(text) {
  gsub(/&/, "\\&amp;", text)
  gsub(/</, "\\&lt;", text)
  gsub(/>/, "\\&gt;", text)
  gsub(/"/, "\\&#34;", text)
  gsub(/'/, "\\&#39;", text)
  gsub(/[+]/, "\\&#43;", text)
  return text
}

# A number as short text: "3", "0.98", "375.04".
function num(x) {
  if (x == int(x)) return sprintf("%d", x)
  return sprintf("%.15g", x)
}

# Print the status line, then one <tbody>: a summary row and a hidden detail row.
function print_html(   status, total_text) {
  status = passed ? "PASS" : "FAIL"
  printf "STATUS %s\n", status

  total_text = format_duration(total_sec)
  if (!total_from_sas && step_count > 0) total_text = total_text " (sum of steps)"

  # The summary row (always visible).
  printf "\n  <tbody data-name=\"%s\" data-errors=\"%d\" data-warnings=\"%d\"\n", esc(name), errors, warnings
  printf "         data-notes=\"%d\" data-runtime=\"%s\" data-status=\"%s\">\n", notes, num(total_sec), status
  printf "    <tr class=\"main\">\n"
  printf "      <td>%s</td>\n", esc(name)
  printf "      <td class=\"num\">%d</td>\n", errors
  printf "      <td class=\"num\">%d</td>\n", warnings
  printf "      <td class=\"num\">%d</td>\n", notes
  printf "      <td class=\"num\">%s</td>\n", esc(total_text)
  printf "      <td class=\"%s\">%s</td>\n", status, status
  printf "    </tr>\n"

  # The detail row (opens when the summary row is clicked).
  printf "    <tr class=\"detail\" hidden>\n"
  printf "      <td colspan=\"6\">\n"
  printf "        \n"
  print_chart()
  print_issues()
  printf "        \n"
  printf "      </td>\n"
  printf "    </tr>\n"
  printf "  </tbody>\n  "
}

# Print the bar chart (SVG) of the slowest steps.
function print_chart(   k, i, longest, y, real_width, cpu_width, wider, label, value, tip) {
  find_slowest()
  printf "        <h3>Top %d slowest steps (by real time)\n", top_count
  printf "          <span class=\"key real\"></span>real time <span class=\"key cpu\"></span>cpu time</h3>\n"
  printf "        \n"
  if (top_count == 0) {
    printf "        No step times found.\n"
    printf "        \n"
    return
  }

  # The longest time (real or cpu) gets the full bar length; the rest are scaled to it.
  longest = 0
  for (k = 1; k <= top_count; k++) {
    if (s_real[top[k]] > longest) longest = s_real[top[k]]
    if (s_cpu[top[k]] > longest) longest = s_cpu[top[k]]
  }

  printf "        <svg width=\"%d\" height=\"%d\">\n", LABEL_AREA + BAR_AREA + VALUE_AREA, top_count * ROW_HEIGHT + 4
  printf "          \n"
  for (k = 1; k <= top_count; k++) {
    i = top[k]
    real_width = bar_width(s_real[i], longest)
    cpu_width = bar_width(s_cpu[i], longest)
    wider = (real_width > cpu_width) ? real_width : cpu_width
    y = (k - 1) * ROW_HEIGHT + 2
    label = s_name[i] "  " line_label(s_line[i], program_line[s_line[i]])
    value = format_duration(s_real[i]) " real / " format_duration(s_cpu[i]) " cpu"
    tip = s_name[i] ": real " format_duration(s_real[i]) ", cpu " format_duration(s_cpu[i])

    # One row: name on the left, real time bar, cpu time bar, times on the right.
    printf "          <g>\n"
    printf "            <title>%s</title>\n", esc(tip)
    printf "            <text x=\"0\" y=\"%d\">%s</text>\n", y + 13, esc(label)
    printf "            <rect class=\"real\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\"></rect>\n", LABEL_AREA, y, real_width, REAL_BAR
    printf "            <rect class=\"cpu\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\"></rect>\n", LABEL_AREA, y + REAL_BAR + 1, cpu_width, CPU_BAR
    printf "            <text x=\"%d\" y=\"%d\">%s</text>\n", LABEL_AREA + wider + 6, y + 13, esc(value)
    printf "          </g>\n"
    printf "          \n"
  }
  printf "        </svg>\n"
  printf "        \n"
}

# Scale a time to a bar length in pixels (at least 1, so it is visible).
function bar_width(sec, longest,   width) {
  width = 0
  if (longest > 0) width = int(sec / longest * BAR_AREA)
  if (width < 1) width = 1
  return width
}

# Print the table of issues, with cause, fix, and example under known ERRORs.
function print_issues(   i, sev, h, n) {
  printf "        <h3>Issues</h3>\n"
  printf "        \n"
  if (finding_count == 0) {
    printf "        No issues found.\n"
    printf "        \n"
    return
  }
  printf "        <table class=\"issues\">\n"
  printf "          \n"
  for (i = 1; i <= finding_count; i++) {
    sev = rule_sev[f_rule[i]]
    n = f_line[i]
    printf "          <tr>\n"
    printf "            <td class=\"sev-%s\">%s</td>\n", sev, sev
    printf "            <td class=\"nowrap\">%s</td>\n", line_label(n, program_line[n])
    printf "            <td>%s</td>\n", esc(log_line[n])
    printf "          </tr>\n"
    printf "          \n"
    h = f_help[i]
    if (h > 0) {
      printf "          <tr>\n"
      printf "            <td></td>\n"
      printf "            <td colspan=\"2\" class=\"help\">\n"
      printf "              <b>Cause:</b> %s<br>\n", esc(help_cause[h])
      printf "              <b>Fix:</b> %s\n", esc(help_fix[h])
      printf "              <pre>%s</pre>\n", esc(help_example[h])
      printf "            </td>\n"
      printf "          </tr>\n"
      printf "          \n"
    }
    printf "          \n"
  }
  printf "        </table>\n"
  printf "        \n"
}
EOF

# ============================================================
# BASH PART: commands, files, and the report page
# ============================================================

# scan_log runs the awk scanner on standard input.
#   $1 = mode ("text" or "html"), $2 = the name shown for this log.
scan_log() {
  # The VAR=value words before awk set environment variables for awk only.
  SASQC_MODE="$1" SASQC_NAME="$2" \
  SASQC_RULES="$RULES" SASQC_EXPLANATIONS="$EXPLANATIONS" \
    awk "$SCAN_AWK"
}

# html_escape makes text safe to put inside the HTML page.
html_escape() {
  local text=$1
  # ${text//a/b} replaces every "a" with "b". The & must be replaced first.
  text=${text//&/&amp;}
  text=${text//</&lt;}
  text=${text//>/&gt;}
  text=${text//\"/&#34;}
  text=${text//\'/&#39;}
  text=${text//+/&#43;}
  printf '%s' "$text"
}

# run_file prints the colored summary of one log.
# Returns 0 when the log passes, 2 when it fails, 1 when it cannot be read.
run_file() {
  local file=$1

  # [ -r file ] is true when the file exists and we may read it.
  if [ ! -r "$file" ]; then
    echo "Error: cannot read file: $file"
    return "$EXIT_ERROR"
  fi

  # Print the summary (the "<" sends the file into awk; awk only reads it).
  scan_log text "$file" < "$file"

  # Run the scanner again in html mode just to get PASS or FAIL.
  local status
  # $(...) captures what a command prints; head -n 1 keeps the first line.
  status=$(scan_log html "$file" < "$file" | head -n 1)
  if [ "$status" = "STATUS PASS" ]; then
    return "$EXIT_OK"
  fi
  return "$EXIT_PROBLEM"
}

# find_log_files prints every .log file under a folder (any case, also
# subfolders), sorted by path, each ending with a zero byte (safe for
# names with spaces).
find_log_files() {
  # find walks through the folder; -iname matches the name ignoring case.
  # sort -z sorts the zero-separated list.
  find "$1" -type f -iname '*.log' -print0 | sort -z
}

# clean_folder removes slashes at the end, and a "./" at the start,
# so "logs/" and "./logs" both become "logs".
clean_folder() {
  local folder=$1
  # ${folder%/} removes one "/" from the end; repeat while there is one.
  while [ "${#folder}" -gt 1 ] && [ "${folder%/}" != "$folder" ]; do
    folder=${folder%/}
  done
  # ${folder#./} removes "./" from the start.
  if [ "${folder#./}" != "$folder" ] && [ "$folder" != "./" ]; then
    folder=${folder#./}
  fi
  printf '%s' "$folder"
}

# run_folder scans all .log files in a folder and writes the HTML report.
# Returns 0 when all logs pass, 2 when any fails, 1 on a file error.
run_folder() {
  local folder=$1
  local clean report file short out status body
  local rows="" total=0 passed=0 lines=""

  clean=$(clean_folder "$folder")
  report="$clean/$REPORT_FILE_NAME"
  if [ "$clean" = "/" ]; then report="/$REPORT_FILE_NAME"; fi
  if [ "$clean" = "." ]; then report="$REPORT_FILE_NAME"; fi

  # Scan each log file. "read -d ''" reads up to the next zero byte.
  while IFS= read -r -d '' file; do
    # Short name relative to the folder, e.g. "sub/a.log".
    # find prints each path starting with the folder exactly as given,
    # so cut that off, then cut the "/" that follows it.
    short=${file#"$folder"}
    while [ "${short#/}" != "$short" ]; do
      short=${short#/}
    done
    total=$((total + 1))

    # A file that cannot be read (locked, no permission) becomes a FAIL row.
    if [ ! -r "$file" ]; then
      rows+=$(unreadable_row "$short")
      lines+="${COLOR_RED}FAIL${COLOR_RESET}  $short"$'\n'
      continue
    fi

    # Scan the log: the first line is the status, the rest is the report row.
    out=$(scan_log html "$short" < "$file")
    status=${out%%$'\n'*}
    body=${out#*$'\n'}
    rows+=$body
    if [ "$status" = "STATUS PASS" ]; then
      passed=$((passed + 1))
      lines+="${COLOR_GREEN}PASS${COLOR_RESET}  $short"$'\n'
    else
      lines+="${COLOR_RED}FAIL${COLOR_RESET}  $short"$'\n'
    fi
  done < <(find_log_files "$folder")

  # Print one short line per log file.
  printf '%s' "$lines"

  # Write the HTML report inside the scanned folder.
  if ! write_report "$report" "$folder" "$total" "$passed" "$rows"; then
    echo "Error: cannot write the report: $report"
    return "$EXIT_ERROR"
  fi
  printf '\n%d of %d passed. Report written: %s\n' "$passed" "$total" "$report"

  if [ "$passed" -eq "$total" ]; then
    return "$EXIT_OK"
  fi
  return "$EXIT_PROBLEM"
}

# unreadable_row prints the report row for a log that cannot be read.
unreadable_row() {
  local name
  name=$(html_escape "$1")
  printf '\n  <tbody data-name="%s" data-errors="0" data-warnings="0"\n' "$name"
  printf '         data-notes="0" data-runtime="0" data-status="FAIL">\n'
  printf '    <tr class="main">\n'
  printf '      <td>%s</td>\n' "$name"
  printf '      <td class="num">0</td>\n      <td class="num">0</td>\n      <td class="num">0</td>\n'
  printf '      <td class="num">0.00 s</td>\n'
  printf '      <td class="FAIL">FAIL</td>\n'
  printf '    </tr>\n'
  printf '    <tr class="detail" hidden>\n'
  printf '      <td colspan="6">\n'
  printf '        \n'
  printf '        <p class="readerror">Cannot read file: %s (no permission, or locked)</p>\n' "$name"
  printf '        \n'
  printf '      </td>\n'
  printf '    </tr>\n'
  printf '  </tbody>\n  '
}

# write_report writes the whole HTML page.
#   $1 = report file, $2 = folder, $3 = total logs, $4 = passed logs, $5 = rows
write_report() {
  local report=$1 folder=$2 total=$3 passed=$4 rows=$5
  local failed=$((total - passed))
  local summary_class="ok" failed_text="" generated

  # The summary box is red when any log failed.
  if [ "$failed" -gt 0 ]; then
    summary_class="bad"
    failed_text=" &middot; $failed failed"
  fi

  # date prints the current date and time in the given layout.
  generated=$(date '+%Y-%m-%d %H:%M')

  # The { ... } > file block sends everything printed inside into the file.
  {
    report_head
    printf '<div class="meta">Folder: %s &middot; Generated: %s</div>\n\n' "$(html_escape "$folder")" "$generated"
    printf '<div class="summary %s">\n' "$summary_class"
    printf '  %d of %d logs passed%s\n' "$passed" "$total" "$failed_text"
    printf '</div>\n\n'
    report_table_head
    printf '%s' "$rows"
    report_tail
  } > "$report"
}

# report_head prints the start of the page: inline CSS, no internet needed.
report_head() {
  cat <<'EOF'
<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">

<title>sasqc report</title>
<style>
  body { font-family: Arial, sans-serif; margin: 24px; color: #222; }
  h1 { margin-bottom: 4px; }
  .meta { color: #666; margin-bottom: 16px; }
  .summary { font-size: 20px; padding: 12px 16px; border-radius: 6px; margin-bottom: 16px; }
  .summary.ok { background: #e3f6e5; color: #1b6e2a; }
  .summary.bad { background: #fde7e7; color: #a61b1b; }
  .controls { margin-bottom: 12px; }
  .controls input, .controls select { padding: 6px; font-size: 14px; }
  table { border-collapse: collapse; width: 100%; }
  th, td { padding: 8px 10px; border-bottom: 1px solid #ddd; text-align: left; }
  th { background: #f2f2f2; cursor: pointer; user-select: none; }
  th.num, td.num { text-align: right; }
  tr.main { cursor: pointer; }
  tr.main:hover { background: #f7f7f7; }
  .PASS { color: #1b6e2a; font-weight: bold; }
  .FAIL { color: #a61b1b; font-weight: bold; }
  tr.detail td { background: #fafafa; }
  .issues td { border: none; padding: 3px 8px; font-family: Consolas, monospace; font-size: 13px; }
  .sev-HIGH { color: #a61b1b; font-weight: bold; }
  .sev-MEDIUM { color: #9a6700; font-weight: bold; }
  .sev-LOW { color: #0b6e8a; }
  .issues td.help { font-family: Arial, sans-serif; background: #fff8e1; border-left: 3px solid #a61b1b; padding: 6px 10px; line-height: 1.4; }
  .nowrap { white-space: nowrap; }
  .help pre { background: #f4f4f4; padding: 6px 8px; margin: 6px 0 2px; font-size: 12px; }
  h3 { font-size: 14px; margin: 8px 0 4px; }
  svg text { font-size: 12px; font-family: Arial, sans-serif; fill: #333; }
  rect.real, .key.real { fill: #4a7bd0; background: #4a7bd0; }
  rect.cpu, .key.cpu { fill: #e39b3b; background: #e39b3b; }
  .key { display: inline-block; width: 12px; height: 10px; margin: 0 4px 0 12px; }
  .readerror { color: #a61b1b; font-weight: bold; }
</style>
</head>
<body>

<h1>sasqc report</h1>
EOF
}

# report_table_head prints the filter box and the table header.
# It ends without a new line, because each row starts with one.
report_table_head() {
  cat <<'EOF'
<div class="controls">
  <input id="search" type="text" placeholder="Filter by file name...">
  <select id="status">
    <option value="">All</option>
    <option value="PASS">PASS only</option>
    <option value="FAIL">FAIL only</option>
  </select>
</div>

<table id="logs">
  <thead>
    <tr>
      <th data-key="name">File</th>
      <th data-key="errors" class="num">ERROR</th>
      <th data-key="warnings" class="num">WARNING</th>
      <th data-key="notes" class="num">Risky NOTE</th>
      <th data-key="runtime" class="num">Run time</th>
      <th data-key="status">Status</th>
    </tr>
  </thead>
EOF
  printf '  '
}

# report_tail prints the end of the page: the inline JavaScript for
# sorting, filtering, and opening rows.
report_tail() {
  cat <<'EOF'

</table>

<script>
  // All log blocks (one <tbody> per log file).
  var table = document.getElementById("logs");
  var blocks = Array.prototype.slice.call(table.tBodies);

  // Click a summary row to show or hide its issues.
  blocks.forEach(function (block) {
    block.rows[0].addEventListener("click", function () {
      block.rows[1].hidden = !block.rows[1].hidden;
    });
  });

  // Click a column header to sort; click again to reverse the order.
  var sortKey = "", sortUp = true;
  table.tHead.addEventListener("click", function (event) {
    var key = event.target.getAttribute("data-key");
    if (!key) return;
    sortUp = (key === sortKey) ? !sortUp : true;
    sortKey = key;
    blocks.sort(function (a, b) {
      var x = a.dataset[key], y = b.dataset[key];
      // Number columns compare as numbers, text columns as text.
      var result = isNaN(x) ? x.localeCompare(y) : Number(x) - Number(y);
      return sortUp ? result : -result;
    });
    blocks.forEach(function (block) { table.appendChild(block); });
  });

  // Hide log blocks that do not match the filter box or status choice.
  function applyFilter() {
    var text = document.getElementById("search").value.toLowerCase();
    var status = document.getElementById("status").value;
    blocks.forEach(function (block) {
      var nameOk = block.dataset.name.toLowerCase().indexOf(text) !== -1;
      var statusOk = status === "" || block.dataset.status === status;
      block.hidden = !(nameOk && statusOk);
    });
  }
  document.getElementById("search").addEventListener("input", applyFilter);
  document.getElementById("status").addEventListener("change", applyFilter);
</script>

</body>
</html>
EOF
}

# run_path scans one log file (summary on screen) or one folder (HTML report).
run_path() {
  # [ -d ] is true for a folder, [ -e ] for anything that exists.
  if [ -d "$1" ]; then
    run_folder "$1"
  elif [ -e "$1" ]; then
    run_file "$1"
  else
    echo "Error: no such file or folder: $1"
    return "$EXIT_ERROR"
  fi
}

# main is where the script starts. "$@" is the list of arguments.
main() {
  # Exactly one argument: a log file or a folder.
  if [ "$#" -eq 1 ]; then
    run_path "$1"
    exit $?
  fi

  # Anything else: show how to use the script.
  echo "$USAGE_TEXT"
  exit "$EXIT_ERROR"
}

main "$@"
