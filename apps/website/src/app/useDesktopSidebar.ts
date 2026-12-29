import { useState } from "react";

const storageKey = "opentickly.sidebar.collapsed";

export function useDesktopSidebar() {
  const [collapsed, setCollapsed] = useState(() => {
    try {
      return localStorage.getItem(storageKey) === "true";
    } catch {
      return false;
    }
  });

  function toggleSidebar() {
    setCollapsed(!collapsed);
    try {
      localStorage.setItem(storageKey, String(!collapsed));
    } catch {
      // Storage can be blocked. Keep the current tab usable.
    }
  }

  return { collapsed, toggleSidebar };
}
