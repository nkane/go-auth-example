import { useEffect, useState } from "react";

type User = {
  id: number;
  provider: string;
  login: string;
  name: string;
  email: string;
  avatar_url: string;
  created_at: string;
  last_login_at: string;
};

type State =
  | { status: "loading" }
  | { status: "anonymous" }
  | { status: "signed-in"; user: User }
  | { status: "error"; message: string };

export default function App() {
  const [state, setState] = useState<State>({ status: "loading" });
  const loginFailed = new URLSearchParams(window.location.search).get("error") === "login_failed";

  useEffect(() => {
    fetch("/api/me")
      .then(async (res) => {
        if (res.status === 401) return setState({ status: "anonymous" });
        if (!res.ok) throw new Error(`/api/me returned ${res.status}`);
        setState({ status: "signed-in", user: (await res.json()) as User });
      })
      .catch((err: Error) => setState({ status: "error", message: err.message }));
  }, []);

  async function logout() {
    await fetch("/logout", { method: "POST" });
    window.history.replaceState(null, "", "/");
    setState({ status: "anonymous" });
  }

  return (
    <main>
      <h1>go-auth-example</h1>
      {loginFailed && state.status === "anonymous" && (
        <p className="error">Login failed. Try again.</p>
      )}

      {state.status === "loading" && <p>Loading…</p>}

      {state.status === "error" && (
        <p className="error">Can't reach the API: {state.message}. Is it running on :3000?</p>
      )}

      {state.status === "anonymous" && (
        <>
          <p>You're not signed in.</p>
          <a className="button" href="/auth/github">
            Sign in with GitHub
          </a>
        </>
      )}

      {state.status === "signed-in" && (
        <section className="card">
          <img src={state.user.avatar_url} alt="" width={72} height={72} />
          <div>
            <h2>{state.user.name || state.user.login}</h2>
            <p>
              @{state.user.login} via {state.user.provider}
            </p>
            {state.user.email && <p>{state.user.email}</p>}
            <p className="muted">
              User #{state.user.id}, first seen {new Date(state.user.created_at).toLocaleString()}
            </p>
            <button onClick={logout}>Sign out</button>
          </div>
        </section>
      )}
    </main>
  );
}
