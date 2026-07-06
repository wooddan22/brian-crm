import React from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import "./styles.css";

const root = document.getElementById("root");

if (!root) {
  throw new Error("wails shell scaffold not implemented");
}

createRoot(root).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
