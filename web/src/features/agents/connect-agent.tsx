export function ConnectAgent({ open }: { open: boolean }) {
  return (
    <details className="section agent-connect" open={open}>
      <summary>Connect an agent</summary>
      <p>
        TimeCodin uses the server address and API key you gave <code>timecodin login</code>. Only times, the project,
        the branch and token counts are sent, never your prompts or code.
      </p>
      <h2>Claude Code and Codex</h2>
      <p>
        Run this once. It adds a few hooks to the settings of each one it finds on your computer, and keeps a backup of
        the old file.
      </p>
      <pre>
        <code>timecodin agent install</code>
      </pre>
      <p>
        In Codex, then type <code>/hooks</code> and trust TimeCodin’s. Codex skips new hooks until you do.
      </p>
      <p>
        <code>timecodin agent status</code> shows what is set up and anything that went wrong;{' '}
        <code>timecodin agent uninstall</code> takes the hooks out again.
      </p>
      <h2>Other agents</h2>
      <p>
        Any agent with hooks can call <code>timecodin hook &lt;name&gt;</code> with JSON on stdin: a{' '}
        <code>session_id</code>, a <code>hook_event_name</code> of <code>prompt</code>, <code>stop</code> or{' '}
        <code>end</code>, and the <code>cwd</code>. Or post events yourself to{' '}
        <code>/api/v1/users/current/agent-events</code>.
      </p>
    </details>
  )
}
