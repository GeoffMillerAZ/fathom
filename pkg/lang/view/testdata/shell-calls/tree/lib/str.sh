str_upper() { tr a-z A-Z; }
str_trim() ( sed 's/ *$//' )
str_join() { local IFS=,; echo "$*"; }
