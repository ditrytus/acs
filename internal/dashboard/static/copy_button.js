// copy_button.js: the "copy" button on every rendered code block (ACS-157),
// kept apart from app.js so it can run, and be tested, without a browser
// (see ../copy_button_test.mjs, run through node by TestCopyButton).

const COPIED_MS = 2000;

// attachCopyButtons gives each <pre><code> block under root one "copy"
// button, a control the page adds on render and the server's HTML never
// carries. A click copies the block's text with env.clipboard; when the
// clipboard refuses, it selects the text through env.selectText so the
// reader can copy it by hand. The button reads "copied" for two seconds.
// Inline code is not under a <pre>, so it gets nothing.
export function attachCopyButtons(root, env) {
  for (const pre of root.querySelectorAll("pre")) {
    const code = pre.querySelector("code");
    if (!code || pre.querySelector(".copy-btn")) continue;
    pre.classList.add("has-copy");
    const btn = env.createElement("button");
    btn.className = "copy-btn";
    btn.setAttribute("type", "button");
    btn.textContent = "copy";
    btn.addEventListener("click", async () => {
      try {
        await env.clipboard.writeText(code.textContent);
      } catch {
        env.selectText(code);
        return;
      }
      btn.textContent = "copied";
      env.setTimeout(() => {
        btn.textContent = "copy";
      }, COPIED_MS);
    });
    pre.appendChild(btn);
  }
}

// browserCopyEnv is the env attachCopyButtons gets in the page.
export function browserCopyEnv() {
  return {
    createElement: (tag) => document.createElement(tag),
    clipboard: navigator.clipboard,
    selectText(node) {
      const range = document.createRange();
      range.selectNodeContents(node);
      const sel = window.getSelection();
      sel.removeAllRanges();
      sel.addRange(range);
    },
    setTimeout: (f, ms) => setTimeout(f, ms),
  };
}
