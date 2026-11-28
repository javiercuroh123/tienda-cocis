"use client";

import { Suspense, useState, type FormEvent } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { Alert, Button, Input } from "../../components/ui";
import { Icon } from "../../components/icons";
import { iniciarSesion } from "../../services/authService";
import { mensajeDeError } from "../../services/api";
import { inicioDe } from "../../lib/permisos";

/** Solo se acepta volver a una ruta interna (evita redirigir a otro sitio). */
function destinoSeguro(next: string | null): string | null {
  return next && next.startsWith("/") && !next.startsWith("//") && !next.startsWith("/login") ? next : null;
}

function FormularioLogin() {
  const router = useRouter();
  const next = destinoSeguro(useSearchParams().get("next"));
  const [correo, setCorreo] = useState("");
  const [clave, setClave] = useState("");
  const [error, setError] = useState("");
  const [enviando, setEnviando] = useState(false);

  async function entrar(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError("");
    setEnviando(true);
    try {
      const usuario = await iniciarSesion(correo, clave);
      router.replace(next || inicioDe(usuario.rol));
    } catch (err) {
      setError(mensajeDeError(err));
      setEnviando(false);
    }
  }

  return (
    <form className="login-card" onSubmit={entrar}>
      <div className="login-brand">
        <span className="logo">
          <Icon name="paquete" size={20} />
        </span>
        <div>
          <p className="login-brand-name">TiendaCocis</p>
          <p className="login-brand-sub">Almacén y logística</p>
        </div>
      </div>
      <div>
        <h1 className="login-title">Iniciar sesión</h1>
        <p className="login-subtitle">Entra con el correo y la contraseña que te dio el administrador.</p>
      </div>
      {error && <Alert tone="danger">{error}</Alert>}
      <Input
        id="correo"
        label="Correo"
        type="email"
        autoComplete="username"
        placeholder="nombre@tiendacocis.pe"
        value={correo}
        onChange={(e) => setCorreo(e.target.value)}
        required
        autoFocus
      />
      <Input
        id="clave"
        label="Contraseña"
        type="password"
        autoComplete="current-password"
        value={clave}
        onChange={(e) => setClave(e.target.value)}
        required
      />
      <Button type="submit" block disabled={enviando}>
        {enviando ? "Ingresando…" : "Ingresar"}
      </Button>
    </form>
  );
}

export default function LoginPage() {
  return (
    <main className="login-page">
      <Suspense fallback={null}>
        <FormularioLogin />
      </Suspense>
    </main>
  );
}
