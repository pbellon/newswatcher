import { Link } from "react-router-dom";
import { EmptyState } from "../components/States";

export function NotFoundPage() {
  return (
    <div style={{ maxWidth: "40rem", margin: "0 auto" }}>
      <EmptyState
        title="Page introuvable"
        action={
          <Link to="/" style={{ color: "var(--link)", textDecoration: "underline" }}>
            Revenir au briefing
          </Link>
        }
      >
        Cette adresse ne correspond à aucune vue de Newswatcher.
      </EmptyState>
    </div>
  );
}
