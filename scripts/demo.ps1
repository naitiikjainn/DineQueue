# Populate an empty local dining room with seven example parties.
param([ValidateRange(1,65535)][int]$Port = 8080)
$ErrorActionPreference = 'Stop'
$api = "http://127.0.0.1:$Port/api"
$board = Invoke-RestMethod "$api/board"
if ($board.waiting.Count -gt 0 -or ($board.tables | Where-Object { $_.party })) {
    throw 'The dining room already has active visits. Finish them before loading the example.'
}

$parties = @(
    @{name='Aarav'; size=2}
    @{name='Diya'; size=3}
    @{name='Ishaan'; size=4}
    @{name='Neha'; size=5}
    @{name='Kabir'; size=7}
    @{name='Sana'; size=6}
    @{name='Aditya'; size=4}
)
$parties | ForEach-Object {
    Invoke-RestMethod "$api/parties" -Method Post -ContentType 'application/json' -Body ($_ | ConvertTo-Json)
} | Select-Object id, name, size, status, table_id

Write-Host "Open http://127.0.0.1:$Port and check out Diya. Aditya takes table 3, while Sana keeps first place."
