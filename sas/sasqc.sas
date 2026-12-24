/* sasqc for SAS - Part 1: check ONE log file.                       */
/* Use:  %sasqc(log=C:\myfolder\mylog.log);                          */
/* It only reads the log. Results stay in WORK and the Results tab.  */
%macro sasqc(log=);

  /* Stop early if the log file is not there. */
  %if not %sysfunc(fileexist(&log)) %then %do;
    %put ERROR: sasqc cannot find the file &log;
    %return;
  %end;

  /* Read the log line by line and keep only the lines with problems. */
  data work.sasqc_issues;
    /* termstr=LF reads both Windows and Linux line endings. */
    infile "&log" lrecl=32767 truncover termstr=LF;
    length severity $6 rule $30 line_number 8 message $500 line lower $32767;
    input line $char32767.;

    /* Remove the Windows carriage return and make a lowercase copy. */
    line = compress(line, '0D'x);
    lower = lowcase(line);
    line_number = _n_;

    /* The rules. The first one that matches wins. =: means "starts with". */
    if line =: 'ERROR' then do; severity='HIGH'; rule='Error'; end;
    else if line =: 'WARNING' then do; severity='MEDIUM'; rule='Warning'; end;
    else if line =: 'NOTE:' then do;
      if index(lower, 'repeats of by') then do; severity='MEDIUM'; rule='MERGE repeats of BY'; end;
      else if index(lower, 'uninitialized') then do; severity='MEDIUM'; rule='Uninitialized variable'; end;
      else if index(lower, 'invalid numeric data') or index(lower, 'invalid data for')
        then do; severity='MEDIUM'; rule='Invalid data'; end;
      else if index(lower, 'values have been converted')
        then do; severity='LOW'; rule='Char/numeric conversion'; end;
      else if index(lower, 'missing values were generated')
        then do; severity='LOW'; rule='Missing values generated'; end;
      else if index(lower, ' 0 observations') then do; severity='LOW'; rule='Zero observations'; end;
    end;

    /* Keep the line only if a rule matched. */
    if severity ne '' then do;
      message = line;
      output;
    end;
    keep severity rule line_number message;
  run;

  /* Count the problems of each level. */
  proc sql noprint;
    create table work.sasqc_summary as
    select coalesce(sum(severity='HIGH'), 0)   as high,
           coalesce(sum(severity='MEDIUM'), 0) as medium,
           coalesce(sum(severity='LOW'), 0)    as low
    from work.sasqc_issues;
  quit;

  /* A log fails if it has any HIGH or MEDIUM problem. */
  data work.sasqc_summary;
    set work.sasqc_summary;
    length result $4;
    if high + medium > 0 then result = 'FAIL';
    else result = 'PASS';
  run;

  /* Show the summary, then the list of problems. */
  title "sasqc: &log";
  proc print data=work.sasqc_summary noobs;
  run;
  proc print data=work.sasqc_issues noobs;
  run;
  title;

%mend sasqc;
