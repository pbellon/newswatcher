import { Component } from "react";
import type { ErrorInfo, ReactNode } from "react";
import { QueryErrorResetBoundary } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ErrorBanner } from "../components/States";
import { translateError } from "../i18n";

interface BoundaryProps {
  resetKey?: string;
  onReset: () => void;
  fallback: (error: unknown, reset: () => void) => ReactNode;
  children: ReactNode;
}

interface BoundaryState {
  error: unknown;
  hasError: boolean;
  errorResetKey: string | undefined;
}

class ErrorBoundaryInner extends Component<BoundaryProps, BoundaryState> {
  state: BoundaryState;

  constructor(props: BoundaryProps) {
    super(props);
    this.state = { error: null, hasError: false, errorResetKey: props.resetKey };
  }

  static getDerivedStateFromError(error: unknown): Partial<BoundaryState> {
    return { error, hasError: true };
  }

  /**
   * Resets a caught error when `resetKey` changes without remounting healthy
   * children (so `<Suspense>` + `useDeferredValue` never flash skeletons).
   */
  static getDerivedStateFromProps(props: BoundaryProps, state: BoundaryState): Partial<BoundaryState> | null {
    if (props.resetKey !== state.errorResetKey) {
      if (state.hasError) {
        return { error: null, hasError: false, errorResetKey: props.resetKey };
      }
      return { errorResetKey: props.resetKey };
    }
    return null;
  }

  componentDidCatch(_error: unknown, _info: ErrorInfo): void {
    // Error is rendered by the fallback UI.
  }

  reset = (): void => {
    this.props.onReset();
    this.setState({ error: null, hasError: false });
  };

  render(): ReactNode {
    if (this.state.hasError) {
      return this.props.fallback(this.state.error, this.reset);
    }
    return this.props.children;
  }
}

export interface QueryErrorBoundaryProps {
  title?: string;
  resetKey?: string;
  className?: string;
  children: ReactNode;
}

/**
 * Combines a React ErrorBoundary with TanStack `QueryErrorResetBoundary`,
 * translating caught `ApiError` codes into localized messages with a Retry action.
 */
export function QueryErrorBoundary({ title, resetKey, className, children }: QueryErrorBoundaryProps) {
  const { t } = useTranslation();

  return (
    <QueryErrorResetBoundary>
      {({ reset }) => (
        <ErrorBoundaryInner
          resetKey={resetKey}
          onReset={reset}
          fallback={(error, retry) => {
            const banner = (
              <ErrorBanner
                title={title ?? t("errors.defaultTitle")}
                message={translateError(error, t)}
                onRetry={retry}
              />
            );
            return className ? <div className={className}>{banner}</div> : banner;
          }}
        >
          {children}
        </ErrorBoundaryInner>
      )}
    </QueryErrorResetBoundary>
  );
}
