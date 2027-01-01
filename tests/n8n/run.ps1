# Runs the test workflows side by side and prints one line for each.
#   .\tests\n8n\run.ps1                                  all three, with the values in .env
#   .\tests\n8n\run.ps1 -Only runs -Problems "D1,D2"     chosen problems
#   .\tests\n8n\run.ps1 -Only proof -Label "commit abc"  one attempt in the proof database
param(
    [ValidateSet("all", "intake", "runs", "proof")][string]$Only = "all",
    [string]$Problems, [string]$SecondsPerMinute, [string]$Label
)
$container = "golden-hour-tests-n8n-1"
$workflows = [ordered]@{ intake = "intake0000000001"; runs = "cityruns00000001"; proof = "proofdb000000001" }

$set = @()
if ($Problems)         { $set += "-e", "PROBLEMS=$Problems" }
if ($SecondsPerMinute) { $set += "-e", "SECONDS_PER_MINUTE=$SecondsPerMinute" }
if ($Label)            { $set += "-e", "PROOF_LABEL=$Label" }

$port = 5681   # the running n8n already uses 5679
$jobs = foreach ($name in $workflows.Keys) {
    if ($Only -ne "all" -and $Only -ne $name) { continue }
    Start-Job -Name $name -ArgumentList $container, $workflows[$name], $port, $set -ScriptBlock {
        param($container, $id, $port, $set)
        $text = docker exec -e "N8N_RUNNERS_BROKER_PORT=$port" @set $container n8n execute --id=$id | Out-String
        # Show only the verdict: the full output can contain request headers, and so the key.
        $line = [regex]::Match($text, '"message": "((INTAKE|RUNS|PROOF) FAILED(\\.|[^"\\])*)"').Groups[1].Value -replace '\\"', "'" -replace ' \[line \d+\]$'
        if (-not $line) { $line = [regex]::Match($text, '"result": "(.*? PASSED)"').Groups[1].Value }
        if (-not $line) { $line = "DID NOT FINISH: open http://localhost:5678 and read the last execution" }
        $line
    }
    $port++
}
$failed = 0
foreach ($job in $jobs) {
    $line = $job | Wait-Job | Receive-Job
    if ($line -notmatch "PASSED$") { $failed++ }
    "{0,-7} {1}" -f $job.Name, $line
}
$jobs | Remove-Job
exit $failed
