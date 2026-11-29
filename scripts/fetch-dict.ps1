$ErrorActionPreference = "Stop"
Set-Location (Split-Path $PSScriptRoot -Parent)

$dictDir = Join-Path (Get-Location) "dict"
New-Item -ItemType Directory -Force -Path $dictDir | Out-Null
$tmpCsv = Join-Path $dictDir "ecdict.tmp.csv"
$outGz = Join-Path $dictDir "ecdict.tsv.gz"

$proxy = ""
try {
    $ie = Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings' -ErrorAction SilentlyContinue
    if ($ie.ProxyEnable -eq 1 -and $ie.ProxyServer) {
        $proxy = $ie.ProxyServer
    }
} catch {}

$url = "https://raw.githubusercontent.com/skywind3000/ECDICT/master/ecdict.csv"
Write-Host "Downloading ECDICT from $url ..." -ForegroundColor Cyan
$curlArgs = @("-fSL", "--max-time", "120", "-o", $tmpCsv)
if ($proxy) {
    $curlArgs = @("-x", $proxy) + $curlArgs
}
$curlArgs += $url
& curl.exe @curlArgs
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "Building compact dict/ecdict.tsv.gz ..." -ForegroundColor Cyan
python -c @"
import csv, gzip, sys
src, dst = sys.argv[1], sys.argv[2]
kept = 0
with open(src, 'r', encoding='utf-8', errors='replace', newline='') as f, gzip.open(dst, 'wt', encoding='utf-8', compresslevel=9) as out:
    reader = csv.DictReader(f)
    for row in reader:
        w = (row.get('word') or '').strip()
        tr = (row.get('translation') or '').strip()
        if not w or not tr:
            continue
        tag = (row.get('tag') or '').strip()
        ph = (row.get('phonetic') or '').strip().replace('\t', ' ')
        tr = tr.replace('\t', ' ').replace('\r', '').replace('\n', '\\n')
        ex = (row.get('exchange') or '').strip().replace('\t', ' ')
        out.write(f'{w}\t{ph}\t{tr}\t{tag}\t{ex}\n')
        kept += 1
print(f'kept={kept}')
"@ $tmpCsv $outGz

Remove-Item -Force $tmpCsv -ErrorAction SilentlyContinue
$sizeMB = [math]::Round((Get-Item $outGz).Length / 1MB, 2)
Write-Host "Done: $outGz ($sizeMB MB)" -ForegroundColor Green
