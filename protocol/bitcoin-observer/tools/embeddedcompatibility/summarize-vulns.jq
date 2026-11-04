[.[] | .osv? // empty] as $advisories |
[.[] | .finding? // empty | select(any(.trace[]?; .function? != null))] as $called |
{
  called_ids: ($called | map(.osv) | unique),
  called: ($called | group_by(.osv) | map(
    .[0] as $finding |
    ($advisories | map(select(.id == $finding.osv)) | .[0]) as $advisory |
    {id: $finding.osv, summary: $advisory.summary,
     fixed_version: $finding.fixed_version,
     sink: $finding.trace[0], entry: $finding.trace[-1],
     finding_count: length}
  )),
  advisory_ids: ($advisories | map(.id) | unique)
}
