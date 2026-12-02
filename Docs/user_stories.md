# Task Flow (Kanban Board) — User Stories

This document describes what a user should be able to do in the Kanban board application and how we'll know each feature is working as expected. It covers the **v1 scope: a single-user app** with boards, tasks, archive, trash and safe saving. Stories are grouped by epic, and each one has a priority to guide implementation.

Because of the deadline, everything that needs more than one person (accounts, sharing, assignment, comments, activity history, live updates) is deferred. Those stories, and the parts of v1 stories that depend on them, are kept in full in [Future scope (deferred from v1)](#future-scope-deferred-from-v1) at the end of this document. v1 stories are numbered US-01 to US-19; these IDs are used in the API spec (`**US-xx.**` notes) and the database schema. Future-scope stories are numbered FS-01 to FS-11.


## Glossary

| Term | Meaning |
|------|---------|
| **Board** | A workspace holding columns and tasks, e.g. "Website Redesign". |
| **Column** | One of the board's fixed stages of work: *To Do*, *In Progress*, *Done*. |
| **Task (card)** | A single piece of work that sits in one column. |
| **Archive** | Hides finished or inactive items from the board but keeps them indefinitely. Archived items are read-only and can be unarchived at any time. |
| **Trash** | Holds deleted tasks until they are restored or permanently deleted. |
| **Permanent delete** | Removes an item for good. It cannot be recovered. |

---

## Epic A — Boards

### US-01: Create a board
**Priority:** Must

As a user, I want to create a board with a name so that I can organise a project's work.

**Acceptance criteria**
- The board name is required and can be up to 100 characters.
- Every board has three fixed columns: **To Do**, **In Progress** and **Done**. Columns cannot be added, renamed, reordered or deleted in v1.
- The new board opens right after it is created.

### US-02: View my boards
**Priority:** Must

As a user, I want to see a list of all my boards so that I can quickly open the one I need.

**Acceptance criteria**
- The list shows each board's name and when it was last updated.
- If I have no boards, I see an empty state with a "Create board" button.

### US-03: Rename a board
**Priority:** Must

As a user, I want to rename a board so that its name stays accurate.

**Acceptance criteria**
- The same validation applies as in US-01.
- The new name appears right away (or the next time I refresh).

---

## Epic B — Create and manage tasks

### US-04: Create a task
**Priority:** Must

As a user, I want to add a task to a column so that I can track a piece of work.

**Acceptance criteria**
- The title is required and can be up to 200 characters. The description is optional and can be up to 5,000 characters.
- The new task appears at the bottom of the chosen column.
- The task records when it was created.

### US-05: View task details
**Priority:** Must

As a user, I want to open a task and see all its details so that I understand the work.

**Acceptance criteria**
- The details view shows the title, description, column, due date, priority, created at and last updated.

### US-06: Edit a task
**Priority:** Must

As a user, I want to edit a task's title and description so that it stays accurate.

**Acceptance criteria**
- The same validation applies as in US-04.
- Changes are saved.

### US-07: Move a task between columns
**Priority:** Must

As a user, I want to drag a task to another column so that its status reflects progress.

**Acceptance criteria**
- Drag and drop moves the task. Keyboard users can do the same with a "Move to…" menu.
- The new column and position are saved, and stay the same after a page refresh.

### US-08: Reorder tasks within a column
**Priority:** Must

As a user, I want to reorder tasks in a column so that the most important work is at the top.

**Acceptance criteria**
- Drag and drop changes the position. The order is saved and stays the same after a page refresh.

### US-09: Set a due date
**Priority:** Should

As a user, I want to set a due date on a task so that deadlines are visible.

**Acceptance criteria**
- The due date shows on the card.
- A task that is overdue and not in the last column (e.g. *Done*) is highlighted.
- The due date can be removed.

### US-10: Set priority
**Priority:** Should

As a user, I want to set a priority (Low / Medium / High) on a task so that the most important tasks stand out at a glance.

**Acceptance criteria**
- Priority is optional, with one value per task.
- The priority shows on the card.
- The priority can be changed or removed.

### US-11: Search and filter tasks
**Priority:** Should

As a user, I want to search by text and filter by priority or due date so that I can find tasks quickly.

**Acceptance criteria**
- The search matches the title and description, ignoring upper and lower case.
- Filters can be combined. Only matching tasks stay visible, and the columns stay in place.
- A "Clear filters" button restores the full view.
- Archived and trashed tasks are not included.

---

## Epic C — Archive, trash, recovery and delete

> **Rule of thumb:** *Archive* = "done with it, keep it". *Trash* = "don't want it, but I can change my mind until I delete it for good". *Permanent delete* = "gone for good".

### US-12: Archive a task
**Priority:** Must

As a user, I want to archive a task so that finished work leaves the board without being lost.

**Acceptance criteria**
- The archived task disappears from its column right away.
- The task keeps all its data (details).

### US-13: View and unarchive tasks
**Priority:** Must

As a user, I want to see a board's archived tasks and unarchive them so that I can bring back work when needed.

**Acceptance criteria**
- An "Archived" view lists the archived tasks, with search, showing the date each was archived.
- Archived tasks are read-only.
- Unarchiving returns a task to its original column, at the bottom.

### US-14: Move a task to trash
**Priority:** Must

As a user, I want to delete a task so that mistakes or unwanted tasks are removed from the board.

**Acceptance criteria**
- "Delete" moves the task to the board's trash. It does **not** delete it permanently.
- A confirmation toast appears.
- Archived tasks can also be moved to trash.

### US-15: View trash and restore tasks
**Priority:** Must

As a user, I want to see trashed tasks and restore them so that I can recover something deleted by mistake.

**Acceptance criteria**
- The trash view lists each task with the date it was deleted.
- Tasks stay in the trash until they are restored or permanently deleted (US-16, US-17).
- A restored task goes back to where it was before (its column, or the archive if it was archived).

### US-16: Permanently delete a task
**Priority:** Must

As a user, I want to permanently delete a task from the trash so that unwanted data is truly removed.

**Acceptance criteria**
- This is only possible for tasks that are in the trash.
- A confirmation dialog warns: "This cannot be undone."
- The task is removed for good.

### US-17: Empty trash
**Priority:** Should

As a user, I want to empty the whole trash at once so that I don't have to delete tasks one by one.

**Acceptance criteria**
- A confirmation dialog shows how many items will be removed.
- All tasks in the board's trash are permanently deleted.

### US-18: Delete a board
**Priority:** Should

As a user, I want to delete a board, with a double confirmation, so that I can remove a project I no longer need without deleting it by accident.

**Acceptance criteria**
- **First confirmation:** a dialog warns "This will permanently delete the board and all its tasks. This cannot be undone." and has **Cancel** and **Continue** buttons.
- **Second confirmation:** I must type the exact board name. The **Delete** button stays disabled until the typed name matches.
- Cancelling at either step leaves the board unchanged.
- After deletion, the board and all its tasks, including archived and trashed ones, are permanently removed. The board can't be restored.
- The board disappears from my board list. Opening its URL shows "Board not found".

---

## Epic D — Reliable saving

### US-19: Handle edits from two places at once
**Priority:** Should

As a user, I want to be told when another client or browser tab changed the same task so that I don't overwrite that change without knowing.

**Acceptance criteria**
- Each task carries a version number or last-updated time. A save made against an outdated version is rejected.
- When that happens, I see the latest version and can choose to re-apply my change or throw it away.
- Moves and reorders made from different clients or tabs at the same time both end up saved, with no task lost or duplicated.

---

## Summary (v1 scope)

| Epic | Must | Should | Could |
|------|:----:|:------:|:-----:|
| A — Boards | US-01, US-02, US-03 | — | — |
| B — Create and manage tasks | US-04–US-08 | US-09, US-10, US-11 | — |
| C — Archive, trash, recovery and delete | US-12–US-16 | US-17, US-18 | — |
| D — Reliable saving | — | US-19 | — |
| **Total (19 stories)** | **13** | **6** | **0** |

---

## Out of scope for v1

This is the original out-of-scope list. It is separate from the deferred stories in the Future scope section below, which are planned work that was postponed.

- Custom columns (adding, renaming, reordering or deleting columns)
- Separate member roles, such as read-only viewers
- Sending email notifications and invitation emails
- File attachments on tasks
- Labels or tags on tasks
- Choosing a board's status by hand (it is always set from the member list)
- Swimlanes, subtasks and links between tasks
- Reports and charts (cumulative flow, cycle time)
- A mobile app (the web app should still work on small screens)
- Single sign-on (SSO) and logging in with other services (OAuth)

---

## Future scope (deferred from v1)

v1 stories are numbered US-01 to US-19 and future-scope stories FS-01 to FS-11 (FS = future scope). Task Flow v1 is a single-user app. The stories below are deferred because of the deadline; none of them is dropped. They are kept here with their original text and acceptance criteria, so they can be picked up in a later release. Most of them depend on user accounts, and several depend on each other.

### Deferred stories at a glance

| Story | Title | Original priority | Why deferred / depends on |
|-------|-------|:-----------------:|---------------------------|
| FS-01 | Sign up | Must | Needs user accounts. Foundation for all multi-user stories. |
| FS-02 | Log in and log out | Must | Needs user accounts and sessions (FS-01). |
| FS-03 | Invite members | Should | Needs accounts (FS-01, FS-02) and board roles. |
| FS-04 | Remove members | Should | Needs members (FS-03). |
| FS-05 | Assign a task | Should | Needs board members (FS-03). |
| FS-06 | Comment on a task | Could | Needs accounts (comment authors). |
| FS-07 | Checklist inside a task | Could | Extra task feature, cut for the deadline. |
| FS-08 | Task activity history | Must | Needs accounts ("who made the change"); depends on the activity log. |
| FS-09 | Board activity feed | Should | Needs the activity log (FS-08) and members (FS-03). |
| FS-10 | See other members' changes live | Could | Needs members and a live-update channel. |
| FS-11 | Undo the last action | Could | Relies on the activity log (FS-08). |

### Summary (future scope)

| Epic | Must | Should | Could |
|------|:----:|:------:|:-----:|
| A — Boards and access | FS-01, FS-02 | FS-03, FS-04 | — |
| B — Create and manage tasks | — | FS-05 | FS-06, FS-07 |
| D — Activity and reliable saving | FS-08 | FS-09 | FS-10, FS-11 |
| **Total (11 stories)** | **3** | **4** | **4** |

Together with the 19 v1 stories this makes 30 stories in all (16 Must, 10 Should, 4 Could).

### Glossary (future scope)

| Term | Meaning |
|------|---------|
| **Owner** | The user who created the board. Has full control over it. |
| **Member** | A user invited to a board by its owner. All members have the same permissions. |
| **Private board** | A board that only its owner is on. Every new board starts as private. |
| **Shared board** | A board the owner has added at least one member to. The status is set automatically. |

In a multi-user release the **Trash** holds deleted tasks until they are restored or the owner permanently deletes them.

### Roles and permissions

There are two roles: the **Owner** and **Members**. There are no separate Editor or Viewer roles, so every member has the same permissions.

| Action | Owner | Member |
|--------|:-----:|:------:|
| View board and tasks | ✅ | ✅ |
| Create, edit, move tasks | ✅ | ✅ |
| Archive, trash, restore tasks | ✅ | ✅ |
| Permanently delete tasks / empty trash | ✅ | ❌ |
| Rename board, manage members | ✅ | ❌ |
| Delete board (with double confirmation) | ✅ | ❌ |

### Epic A — Boards and access

### FS-01: Sign up
**Priority:** Must

As a new user, I want to create an account with my name, email and password so that I can have my own boards.

**Acceptance criteria**
- The email must be in a valid format and not already registered. Otherwise an error says why.
- The password must be at least 8 characters.
- After sign-up I am logged in and taken to my (empty) board list.

### FS-02: Log in and log out
**Priority:** Must

As a registered user, I want to log in and log out so that only I can reach my boards.

**Acceptance criteria**
- Correct email and password log me in and show my board list.
- A wrong email or password shows a general message ("Invalid email or password") that does not say which field was wrong.
- Logging out ends my session. Opening a board URL afterwards sends me to the login page.
- Pages that need an account cannot be reached without logging in.

### FS-03: Invite members
**Priority:** Should

As a board owner, I want to invite people by email so that my team can work on the board.

**Acceptance criteria**
- An invited email that belongs to a registered user adds that user to the board as a member.
- An unregistered email shows "User not found" (sending invitation emails is out of scope for v1).
- Inviting someone who is already a member shows a message and changes nothing.
- When the first member is added, the board's status changes from **Private** to **Shared** automatically.

### FS-04: Remove members
**Priority:** Should

As a board owner, I want to remove a member from a board so that I control who has access.

**Acceptance criteria**
- A removed member can no longer see the board.
- The owner cannot remove themselves.
- Tasks assigned to the removed member become unassigned.
- When the last member is removed and only the owner is left, the board's status changes back to **Private** automatically.

### Epic B — Create and manage tasks

### FS-05: Assign a task
**Priority:** Should

As a board member, I want to assign a task to a board member so that everyone knows who is responsible.

**Acceptance criteria**
- Only board members can be chosen as assignees. A task has at most one assignee.
- The assignee's name or avatar shows on the card.
- The task can be unassigned.

### FS-06: Comment on a task
**Priority:** Could

As a board member, I want to comment on a task so that discussion stays with the work.

**Acceptance criteria**
- A comment cannot be empty and can be up to 2,000 characters. It shows its author and time.
- Authors can edit or delete their own comments.

### FS-07: Checklist inside a task
**Priority:** Could

As a board member, I want to add checklist items to a task so that I can break it into steps.

**Acceptance criteria**
- Checklist items can be added, ticked, unticked, edited and removed.
- The card shows progress, e.g. `2 / 5`.

### Epic D — Activity and reliable saving

### FS-08: Task activity history
**Priority:** Must

As a board member, I want to see a task's history so that I know who changed what and when.

**Acceptance criteria**
- The following are recorded: created, title or description edited, moved (from → to), assigned or unassigned, due date or priority changed, archived, unarchived, trashed, restored.
- Each entry shows who made the change, what changed and when (relative time, e.g. "2 hours ago", with the exact time on hover).
- Entries are shown newest first and cannot be edited or deleted by users.

### FS-09: Board activity feed
**Priority:** Should

As a board member, I want to see recent activity across the whole board so that I can catch up on what the team did.

**Acceptance criteria**
- The feed shows the latest activity across all tasks and membership changes, with paging or "load more".
- Clicking an entry opens the related task, if the task still exists.
- The feed can be filtered by member.

### FS-10: See other members' changes live
**Priority:** Could

As a board member, I want the board to update when others make changes so that I always see the current state without refreshing.

**Acceptance criteria**
- Created, edited, moved, archived and trashed tasks appear for other open sessions within a few seconds.
- A live update does not interrupt text I am currently typing.

### FS-11: Undo the last action
**Priority:** Could

As a user, I want to undo my last action so that I can quickly fix a mistake.

**Acceptance criteria**
- Undo works for move, reorder, archive, trash and field edits, using Ctrl/Cmd+Z or the toast button.
- The undo itself is saved and recorded in the activity log.
