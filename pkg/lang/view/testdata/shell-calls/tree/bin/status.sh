status() {
  old_report
  log_info up
  "$RUNNER" go
  jq . f
}
report_v2() { uptime; df -h; }
