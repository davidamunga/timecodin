---
"timecodin": minor
---

**Less leaves your computer.** The editor extension now sends where a file is inside its project, such as `src/app.ts`, instead of its full path. For work you can't name, run `timecodin private on` in the project's folder, or "Make This Project Private" in the editor: the server then gets a made-up name, and no branch or file names. [How it works](https://github.com/davidamunga/timecodin#connect-your-editor).

Each computer needs the new `timecodin` program for this. A "Hide files" rule that starts with `/` doesn't match files sent the new way: start it with the project's name or a folder inside it instead.
