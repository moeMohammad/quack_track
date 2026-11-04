import { Component } from 'react';
import type { ReactNode } from 'react';

interface Props {
  children: ReactNode;
  /** The error clears when this changes, so navigating away recovers the view. */
  resetKey?: string;
}

interface State {
  failed: boolean;
}

/**
 * Keeps a render error from blanking the page. The fallback avoids the router
 * and query client because the top-level boundary sits outside them, and it
 * reloads rather than re-renders because React.lazy caches a failed chunk.
 */
export class ErrorBoundary extends Component<Props, State> {
  state: State = { failed: false };

  static getDerivedStateFromError(): State {
    return { failed: true };
  }

  componentDidUpdate(previous: Props) {
    if (this.state.failed && previous.resetKey !== this.props.resetKey) {
      this.setState({ failed: false });
    }
  }

  render() {
    return this.state.failed ? <ErrorFallback /> : this.props.children;
  }
}

function ErrorFallback() {
  return (
    <main className="container page-shell" style={{ textAlign: 'center', padding: '60px 20px' }}>
      <div className="card" role="alert" style={{ padding: 40, maxWidth: 540, margin: '0 auto' }}>
        <h1 style={{ margin: 0, fontSize: 32, letterSpacing: '-0.02em' }}>Something went wrong</h1>
        <p style={{ margin: '16px 0 24px', color: 'var(--text-dim)', lineHeight: 1.6 }}>
          This page hit an unexpected error. Reloading usually fixes it.
        </p>
        <div style={{ display: 'flex', gap: 8, justifyContent: 'center', flexWrap: 'wrap' }}>
          <button type="button" className="btn btn-primary" onClick={() => window.location.reload()}>
            Reload page
          </button>
          <a href="/" className="btn btn-ghost" style={{ textDecoration: 'none' }}>
            Go home
          </a>
        </div>
      </div>
    </main>
  );
}
