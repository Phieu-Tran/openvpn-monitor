import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { I18nProvider } from "react-aria-components";
import { App } from "./App";
import { Login } from "./Login";
import type { Me } from "./lib";
import "./app.css";

// Root asks the dash who is logged in; nobody = the login form (also when the dash does not answer).
function Root() {
  const [me, setMe] = useState<Me>();
  useEffect(() => {
    fetch("api/me", { cache: "no-store" }).then((r) => r.json()).then(setMe, () => setMe({ user: "", role: "", allow: null, users: true }));
  }, []);
  if (!me) return null;
  return me.user ? <App me={me} /> : <Login noUsers={!me.users} />;
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <I18nProvider locale="en-GB">
      <Root />
    </I18nProvider>
  </StrictMode>,
);
