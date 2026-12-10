import React from "react";
import ReactDOM from "react-dom/client";
import App from "./App";
import { TooltipProvider } from "@/components/ui/menu";
import "./index.css";

const root = document.getElementById("root");
if (!root) throw new Error("Root element missing");

ReactDOM.createRoot(root).render(
  <React.StrictMode>
    <TooltipProvider delayDuration={300} skipDelayDuration={120}>
      <App />
    </TooltipProvider>
  </React.StrictMode>,
);
