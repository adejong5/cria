# Attachments

<Status />

A task can carry files and photos. Everyone who can see the task can open and download them; everyone who can change the task can add and remove them.

## Adding files

Open a task. **Attachments** is near the end of the panel. There are four ways to add a file:

- **Add files** opens the file chooser. You can pick several.
- **Take a photo** opens the camera. It shows on phones and tablets.
- **Drop** files anywhere on the open task.
- **Paste** a copied file or picture while the task is open. Copied text that comes with a picture of itself, as from a document, is pasted as text.

Each file shows how much of it has been sent, with **Cancel** beside it. Files are sent one after the other. A file cancelled part of the way never reaches the server. Once all of a file has gone it says "Saving…" and can no longer be cancelled; remove it afterwards instead. If you close the task while files are still going, they keep going; open the task again to see them or cancel one.

## The size limit

The server sets the largest file it takes; the default is 20 MB. The limit is written under **Add files**. A file over it is turned down before any of it is sent, with the limit named. Your other files still go.

The administrator changes the limit with `files.maxsize`.

## Pictures and other files

A picture shows as a small copy. Select it to see it large; **Download the original** there saves the file as it was added. Every file, pictures too, has **Download** in its row.

Cria shows the small copies the server makes. It never loads the original into the page, so a picture can't do anything by being looked at. A picture the server can't make a copy of (some formats, or a very large one) says "No preview" and can still be downloaded.

## Removing

The ✕ beside a file removes it, after asking once more. Removing can't be undone.

## When attachments are turned off

An administrator can turn attachments off for the whole server (`service.enabletaskattachments`). The panel then has no Attachments section.
