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

# Health and boards (getHealth, listBoards, createBoard, getBoard, renameBoard)
Invoke-CurlRequest -Method GET -Path "/health" | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards" | Out-Null

$board = Invoke-CurlRequest -Method POST -Path "/api/v1/boards" -ExpectedStatus 201 -Body @{
    name = "Curl demo board"
}
$boardId = $board.id
$todoColumnId = ($board.columns | Where-Object { $_.kind -eq "todo" }).id
$inProgressColumnId = ($board.columns | Where-Object { $_.kind -eq "in_progress" }).id
$doneColumnId = ($board.columns | Where-Object { $_.kind -eq "done" }).id

Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId" | Out-Null
Invoke-CurlRequest -Method PATCH -Path "/api/v1/boards/$boardId" -Body @{
    name = "Curl demo board renamed"
} | Out-Null

# Validation errors list every invalid field (422).
Invoke-CurlRequest -Method POST -Path "/api/v1/boards/$boardId/tasks" -ExpectedStatus 422 -Body @{
    column_id = $todoColumnId
    title     = "   "
    priority  = "urgent"
} | Out-Null

# Create tasks (createTask), then list, search and filter them (listTasks), and get one (getTask).
$task = Invoke-CurlRequest -Method POST -Path "/api/v1/boards/$boardId/tasks" -ExpectedStatus 201 -Body @{
    column_id   = $todoColumnId
    title       = "Curl API task"
    description = "Created from the curl request collection"
    due_date    = "2030-01-15"
    priority    = "high"
}
$taskId = $task.id

$secondTask = Invoke-CurlRequest -Method POST -Path "/api/v1/boards/$boardId/tasks" -ExpectedStatus 201 -Body @{
    column_id = $todoColumnId
    title     = "Task to move"
    priority  = "medium"
}
$secondTaskId = $secondTask.id

$anchorTask = Invoke-CurlRequest -Method POST -Path "/api/v1/boards/$boardId/tasks" -ExpectedStatus 201 -Body @{
    column_id = $inProgressColumnId
    title     = "Move target"
}
$anchorTaskId = $anchorTask.id

Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId/tasks" | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId/tasks?state=active&q=Curl&column_id=$todoColumnId&priority=high&due_from=2029-01-01&due_to=2031-01-01&limit=10" | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId/tasks?priority=medium&priority=high&limit=1" | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/tasks/$taskId" | Out-Null

# Edit with the version from create (1). null clears a field (updateTask).
Invoke-CurlRequest -Method PATCH -Path "/api/v1/tasks/$taskId" -Body @{
    version     = $task.version
    title       = "Updated curl API task"
    description = $null
    priority    = "medium"
} | Out-Null

# The same old version again gives 409 with the latest task.
Invoke-CurlRequest -Method PATCH -Path "/api/v1/tasks/$taskId" -ExpectedStatus 409 -Body @{
    version = $task.version
    title   = "This stale update should conflict"
} | Out-Null

# Move the second task into In Progress, directly above the anchor task, then to Done (moveTask).
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$secondTaskId/move" -Body @{
    column_id      = $inProgressColumnId
    before_task_id = $anchorTaskId
} | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId/tasks?column_id=$inProgressColumnId" | Out-Null
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$secondTaskId/move" -Body @{
    column_id = $doneColumnId
} | Out-Null

# Archive, unarchive, trash and restore the first task.
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$taskId/archive" | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId/tasks?state=archived" | Out-Null
# Archived tasks are read-only: editing returns 409 task_not_active.
Invoke-CurlRequest -Method PATCH -Path "/api/v1/tasks/$taskId" -ExpectedStatus 409 -Body @{
    version = 3
    title   = "Cannot edit an archived task"
} | Out-Null
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$taskId/unarchive" | Out-Null
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$taskId/trash" | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId/tasks?state=trashed" | Out-Null
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$taskId/restore" | Out-Null

# Permanent delete only works for trashed tasks (409 task_not_trashed otherwise).
Invoke-CurlRequest -Method DELETE -Path "/api/v1/tasks/$taskId" -ExpectedStatus 409 | Out-Null
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$taskId/trash" | Out-Null
Invoke-CurlRequest -Method DELETE -Path "/api/v1/tasks/$taskId" -ExpectedStatus 204 | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/tasks/$taskId" -ExpectedStatus 404 | Out-Null

# Empty the remaining trash (emptyTrash) and check the board counts.
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$secondTaskId/trash" | Out-Null
Invoke-CurlRequest -Method DELETE -Path "/api/v1/boards/$boardId/trash" | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId" | Out-Null

# Deleting a board needs the exact board name (deleteBoard).
Invoke-CurlRequest -Method DELETE -Path "/api/v1/boards/${boardId}?confirm_name=wrong%20name" -ExpectedStatus 422 | Out-Null
Invoke-CurlRequest -Method DELETE -Path "/api/v1/boards/${boardId}?confirm_name=Curl%20demo%20board%20renamed" -ExpectedStatus 204 | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId" -ExpectedStatus 404 | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards" | Out-Null

Write-Host "`nFinished exercising all 17 Task Flow operations."
