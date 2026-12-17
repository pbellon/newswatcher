import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { EmptyState } from "../components/States";

export function NotFoundPage() {
  const { t } = useTranslation();
  return (
    <div style={{ maxWidth: "40rem", margin: "0 auto" }}>
      <EmptyState
        title={t("notFound.title")}
        action={
          <Link to="/" style={{ color: "var(--link)", textDecoration: "underline" }}>
            {t("notFound.backHome")}
          </Link>
        }
      >
        {t("notFound.body")}
      </EmptyState>
    </div>
  );
}
