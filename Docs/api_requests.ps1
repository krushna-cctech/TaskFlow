$ErrorActionPreference = "Stop"

# Start the API with: go run ./cmd
# Optional: set TODO_API_BASE_URL to another server URL.
$baseUrl = if ($env:TODO_API_BASE_URL) {
    $env:TODO_API_BASE_URL.TrimEnd("/")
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

# Health and board operations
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
$board = Invoke-CurlRequest -Method PATCH -Path "/api/v1/boards/$boardId" -Body @{
    name = "Curl demo board renamed"
}
Invoke-CurlRequest -Method GET -Path "/api/v1/boards" | Out-Null

# Create tasks, then exercise task listing, search and filters.
$task = Invoke-CurlRequest -Method POST -Path "/api/v1/boards/$boardId/tasks" -ExpectedStatus 201 -Body @{
    column_id   = $todoColumnId
    title       = "Curl API task"
    description = "Created from the curl request collection"
    assignee_id = 1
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
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId/tasks?state=active&q=Curl&column_id=$todoColumnId&assignee_id=1&priority=high&due_from=2029-01-01&due_to=2031-01-01&overdue=false&limit=10" | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId/tasks?unassigned=true&priority=medium" | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/tasks/$taskId" | Out-Null

# Update uses the task version returned by create (initially 1).
Invoke-CurlRequest -Method PATCH -Path "/api/v1/tasks/$taskId" -Body @{
    version     = $task.version
    title       = "Updated curl API task"
    description = $null
    assignee_id = $null
    priority    = "medium"
} | Out-Null

# Demonstrate optimistic concurrency: the stale version should return 409.
Invoke-CurlRequest -Method PATCH -Path "/api/v1/tasks/$taskId" -ExpectedStatus 409 -Body @{
    version = $task.version
    title   = "This stale update should conflict"
} | Out-Null

# Move/reorder the second task into In Progress, directly above the anchor task.
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$secondTaskId/move" -Body @{
    column_id      = $inProgressColumnId
    before_task_id = $anchorTaskId
} | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId/tasks?state=active&column_id=$inProgressColumnId" | Out-Null
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$secondTaskId/move" -Body @{
    column_id = $doneColumnId
} | Out-Null

# Archive, unarchive, trash, restore, then permanently delete the first task.
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$taskId/archive" | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId/tasks?state=archived" | Out-Null
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$taskId/unarchive" | Out-Null
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$taskId/trash" | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId/tasks?state=trashed" | Out-Null
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$taskId/restore" | Out-Null

# Trash the task again so permanent deletion is allowed.
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$taskId/trash" | Out-Null
Invoke-CurlRequest -Method DELETE -Path "/api/v1/tasks/$taskId" -ExpectedStatus 204 | Out-Null

# Empty the remaining trash, check the board, then delete it by confirming its name.
Invoke-CurlRequest -Method POST -Path "/api/v1/tasks/$secondTaskId/trash" | Out-Null
Invoke-CurlRequest -Method DELETE -Path "/api/v1/boards/$boardId/trash" | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards/$boardId" | Out-Null
Invoke-CurlRequest -Method DELETE -Path "/api/v1/boards/${boardId}?confirm_name=Curl%20demo%20board%20renamed" -ExpectedStatus 204 | Out-Null
Invoke-CurlRequest -Method GET -Path "/api/v1/boards" | Out-Null

Write-Host "`nFinished exercising all implemented board/task endpoints."
