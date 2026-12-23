---
"timecodin": minor
---

**Setting up takes three short steps.** After signing up, a small guide asks who you are, gives you the one command that connects your computer, and waits with you until your first code arrives. It moves on by itself, every step can be skipped, and it comes back until your time arrives or you say "later".

**Your own TimeCodin starts with one command.** `curl -fsSL https://timecodin.com/install.sh | TIMECODIN_LOCAL=1 sh` installs it, starts it, connects your computer and opens it in your browser, already signed in, to choose a password. No copying an API key. On any new server, `timecodin serve` prints a link that does the same; it works once, and stops being offered when the account has a password.
