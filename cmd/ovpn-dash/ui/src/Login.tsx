import { Alert, Button, Input, Label, TextField } from "@heroui/react";
import { useState } from "react";
import { Brand, ThemeButton } from "./ui";
import { AuthLayout } from "./ui/blocks/auth-layout/component";

export async function logout() {
  await fetch("api/logout", { method: "POST" }).catch(() => {});
  location.reload();
}

export function Login({ noUsers }: { noUsers: boolean }) {
  const [user, setUser] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const r = await fetch("api/login", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ user, password }) });
      if (r.ok) return location.reload();
      setError((await r.json().catch(() => null))?.error || `HTTP ${r.status}`);
    } catch (e) {
      setError((e as Error).message);
    }
    setBusy(false);
  };
  return (
    <AuthLayout brand={<Brand />} brandHref="./" corner={<ThemeButton />} title="Log in" subtitle="With the user and password an admin gave you."
      className="text-foreground">
      <form onSubmit={submit} className="grid gap-4">
        {noUsers && (
          <Alert status="warning"><Alert.Indicator /><Alert.Content>
            <Alert.Title>No login yet</Alert.Title>
            <Alert.Description>On the dash host: <code className="mono">docker compose exec dash /app -passwd &lt;name&gt;</code> adds the first admin; log in here and add the others on the Accounts page.</Alert.Description>
          </Alert.Content></Alert>
        )}
        {error && <Alert status="danger" role="alert"><Alert.Indicator /><Alert.Content><Alert.Title>{error}</Alert.Title></Alert.Content></Alert>}
        <TextField name="username" value={user} onChange={setUser} isRequired autoFocus>
          <Label>User</Label><Input variant="secondary" autoComplete="username" />
        </TextField>
        <TextField name="password" type="password" value={password} onChange={setPassword} isRequired>
          <Label>Password</Label><Input variant="secondary" autoComplete="current-password" />
        </TextField>
        <Button type="submit" isPending={busy} fullWidth>Log in</Button>
      </form>
    </AuthLayout>
  );
}
