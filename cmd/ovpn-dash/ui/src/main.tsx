import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { I18nProvider } from "react-aria-components";
import { App } from "./App";
import { Login } from "./Login";
import "./app.css";

// Root asks the dash who is logged in; "" with login on = show the login form.
function Root() {
  const [me, setMe] = useState<{ user: string; login: boolean }>();
  useEffect(() => {
    fetch("api/me", { cache: "no-store" }).then((r) => r.json()).then(setMe, () => setMe({ user: "", login: false }));
  }, []);
  if (!me) return null;
  return me.login && !me.user ? <Login /> : <App me={me.user} />;
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <I18nProvider locale="en-GB">
      <Root />
    </I18nProvider>
  </StrictMode>,
);
