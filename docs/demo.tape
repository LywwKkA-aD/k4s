# k4s demo tape — recorded with VHS (https://github.com/charmbracelet/vhs)
#
# Run from repo root:
#   make demo                                  # k3s + the demo workloads
#   make gif                                   # builds bin/k4s, writes docs/demo.gif
#
# The walk, in order, so a viewer can read the header at the top and the
# kubectl command in the footer at the bottom:
#
#   dashboard (panels, the next suggestion, zoom, help map)
#     → pods (filter, describe, YAML, Esc back as it was)
#     → deployment logs across pods (search)
#     → events (warnings) → top → copy → home → quit and the recap.

Output docs/demo.gif

Set Shell             "zsh"
Set FontSize          14
Set Width             1280
Set Height            720
Set Theme             "Catppuccin Mocha"
Set TypingSpeed       60ms
Set PlaybackSpeed     1.0
Set Framerate         25
Set LoopOffset        0%

Hide
Type "export PATH=$(pwd)/bin:$PATH KUBECONFIG=$(pwd)/.kube/config XDG_STATE_HOME=/tmp/k4s-demo-state" Enter
Type "clear" Enter
Show

# === 1. Launch: the dashboard ===============================================
Type "k4s"
Sleep 500ms
Enter
Sleep 5s

# === 2. Panels: each one is a kubectl command ===============================
Tab
Sleep 1.5s
Tab
Sleep 1.5s
Tab
Sleep 1.5s
Down
Sleep 800ms
Down
Sleep 1.2s

# Zoom the pods panel, and back.
Type "z"
Sleep 2.5s
Type "z"
Sleep 1s

# === 3. The next suggestion: why does it keep crashing? =====================
Type "0"
Sleep 800ms
Down
Sleep 1.5s
Enter
Sleep 3.5s
Escape
Sleep 1.2s

# === 4. Help: keys and the dashboard map ====================================
Type "?"
Sleep 4s
Type "?"
Sleep 1s

# === 5. Pods: filter, describe, YAML, back as it was ========================
Type ":"
Sleep 500ms
Type "pods k4s-demo"
Sleep 800ms
Enter
Sleep 2.5s
Type "/"
Sleep 500ms
Type "nginx"
Sleep 1.2s
Enter
Sleep 1.2s
Enter
Sleep 3.5s
Down
Sleep 300ms
Down
Sleep 300ms
Down
Sleep 300ms
Down
Sleep 800ms
Type "o"
Sleep 3s
Escape
Sleep 1.2s
Escape
Sleep 2s

# === 6. Deployment logs: every pod in one stream ============================
Type ":"
Sleep 500ms
Type "deploy k4s-demo"
Sleep 800ms
Enter
Sleep 2.5s
Type "l"
Sleep 1.2s
Enter
Sleep 3.5s
Type "/"
Sleep 500ms
Type "log"
Sleep 800ms
Enter
Sleep 1.5s
Type "n"
Sleep 800ms
Type "n"
Sleep 1.2s
Escape
Sleep 800ms
Escape
Sleep 1.2s

# === 7. Events: only the warnings ===========================================
Type ":"
Sleep 500ms
Type "events -A"
Sleep 800ms
Enter
Sleep 2.5s
Type "W"
Sleep 2.5s

# === 8. Top: pods, then nodes ===============================================
Type ":"
Sleep 500ms
Type "top -A"
Sleep 800ms
Enter
Sleep 3s
Type "n"
Sleep 2.5s

# === 9. Copy the footer's command ===========================================
Type "y"
Sleep 2.5s

# === 10. Home, quit, and the session's commands in the scrollback ===========
Type "q"
Sleep 2.5s
Type "q"
Sleep 4s
