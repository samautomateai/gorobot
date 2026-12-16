# Go formatting

Run `task fmt` to format cmd and internal recursively, and `task fmt:check` to reject noncanonical Go source. CI runs both after the existing clean-tree generation check and publishes a remediation patch. A nonempty tracked formatting diff fails the job. Formatting debt must be committed as a separate reviewed change. New Go source roots must be added to both commands.
