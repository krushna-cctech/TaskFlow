$ErrorActionPreference = "Stop"

# Start the API with: go run .
# Optional: set TASKFLOW_API_BASE_URL to another server URL (for example when
# the API runs with -http.addr :9090).
$baseUrl = if ($env:TASKFLOW_API_BASE_URL) {
    $env:TASKFLOW_API_BASE_URL.TrimEnd("/")
} else {
    "http://localhost:8080"
}

function ConvertTo-CompactJson {
    param([Parameter(Mandatory = $true)]$Value)
    ConvertTo-Json -InputObject $Value -Depth 10 -Compress
}

function Invoke-CurlRequest {
    param(
        [Parameter(Mandatory = $true)][string]$Method,
        [Parameter(Mandatory = $true)][string]$Path,
        $Body = $null,
        [int]$ExpectedStatus = 200
    )

    $bodyFile = $null
    try {
        $arguments = @(
            "--silent",
            "--show-error",
            "--request", $Method,
            "--header", "Accept: application/json",
            "--write-out", "`n%{http_code}"
        )
        if ($null -ne $Body) {
            $bodyFile = Join-Path $env:TEMP ("taskflow-curl-body-" + [guid]::NewGuid().ToString("N") + ".json")
            $bodyBytes = [System.Text.Encoding]::UTF8.GetBytes((ConvertTo-CompactJson $Body))
            [System.IO.File]::WriteAllBytes($bodyFile, $bodyBytes)
            $arguments += @("--header", "Content-Type: application/json", "--data-binary", "@$bodyFile")
        }

        Write-Host "`n$Method $Path"
        $rawLines = & curl.exe @arguments "$baseUrl$Path"
        if ($LASTEXITCODE -ne 0) {
            throw "curl.exe failed for $Method $Path (exit code $LASTEXITCODE)"
        }
    } finally {
        if ($bodyFile -and (Test-Path -LiteralPath $bodyFile)) {
            Remove-Item -LiteralPath $bodyFile -Force
        }
    }

    $raw = $rawLines -join "`n"
    $statusSeparator = $raw.LastIndexOf("`n")
    if ($statusSeparator -lt 0) {
        throw "curl.exe did not return an HTTP status for $Method $Path"
    }

    $responseBody = $raw.Substring(0, $statusSeparator)
    $status = [int]$raw.Substring($statusSeparator + 1).Trim()
    if ($status -ne $ExpectedStatus) {
        throw "Expected HTTP $ExpectedStatus but got HTTP $status for $Method $Path. Response: $responseBody"
    }

    Write-Host "HTTP $status"
    if ([string]::IsNullOrWhiteSpace($responseBody)) {
        return $null
    }

    Write-Host $responseBody
    return ($responseBody | ConvertFrom-Json)
}

# The API has one built-in board (id 1) with the columns To Do (1),
# In Progress (2) and Done (3).
$boardId = 1
Invoke-CurlRequest -Method GET -Path "/health" | Out-Null

# Validation errors list every invalid field (422).
Invoke-CurlRequest -Method POST -Path "/api/v1/boards/$boardId/tasks" -ExpectedStatus 422 -Body @{
    column_id = 1
    title     = "   "
    priority  = "urgent"
} | Out-Null

# 1. Create a todo
$task = Invoke-CurlRequest -Method POST -Path "/api/v1/boards/$boardId/tasks" -ExpectedStatus 201 -Body @{
    column_id   = 1
    title       = "Curl API task"
    description = "Created from the curl request collection"
    due_date    = "2030-01-15"
    priority    = "high"
}
$taskId = $task.id
Invoke-CurlRequest -Method POST -Path "/api/v1/boards/$boardId/tasks" -ExpectedStatus 201 -Body @{
    column_id = 2
    title     = "Second task"
} | Out-Null

# 2. Get one todo
Invoke-CurlRequest -Method GET -Path "/api/v1/tasks/$taskId" | Out-Null

# 3. Get many todos: all, one column, and a search
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId/tasks" | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId/tasks?column_id=1" | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId/tasks?q=curl" | Out-Null

# 4. Update a todo with the version from create (1). An old version gives 409.
Invoke-CurlRequest -Method PATCH -Path "/api/v1/tasks/$taskId" -Body @{
    version  = $task.version
    title    = "Updated curl API task"
    priority = "medium"
} | Out-Null
Invoke-CurlRequest -Method PATCH -Path "/api/v1/tasks/$taskId" -ExpectedStatus 409 -Body @{
    version = $task.version
    title   = "This stale update should conflict"
} | Out-Null

# 5. Delete a todo
Invoke-CurlRequest -Method DELETE -Path "/api/v1/tasks/$taskId" -ExpectedStatus 204 | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/tasks/$taskId" -ExpectedStatus 404 | Out-Null

Write-Host "`nFinished exercising create, get one, get many, update and delete."
