import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import "./style.css";

// There, the window's own buttons lie over the page.
document.documentElement.classList.toggle("in-mac-window", /Mac(?!.*(Chrome|Safari|Firefox))/.test(navigator.userAgent));

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
