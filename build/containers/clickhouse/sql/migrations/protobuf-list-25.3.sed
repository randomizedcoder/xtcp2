# ClickHouse 25.3 looks up the row message inside Envelope. Move the closing
# brace below XtcpFlatRecord and omit the service definitions that use the
# top-level name. Preserve the field numbers, including Envelope.row = 10.
/^message Envelope {/,/^};/ {
    /^};/d
}
/^service XTCPFlatRecordService/ {
    s/.*/};/
    q
}
