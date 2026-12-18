import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import "./style.css";

// Nothing leads away from the app, nor to another program. On macOS and Linux Go
// sees to that, but Wails does not let it on Windows. This comes before all other
// scripts, so that none can overrule it.
window.navigation?.addEventListener("navigate", (e) => e.preventDefault(), true);

// There, the window's own buttons lie over the page.
document.documentElement.classList.toggle("in-mac-window", /Mac(?!.*(Chrome|Safari|Firefox))/.test(navigator.userAgent));

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);

// A line to try the checks with. Not for merging.
