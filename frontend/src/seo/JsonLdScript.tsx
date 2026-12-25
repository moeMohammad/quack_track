import { useEffect } from 'react';
import { serializeJsonLd, type BreadcrumbJsonLd, type JsonLdObject } from './jsonLd';

type JsonLdProps = {
  items: Array<JsonLdObject | BreadcrumbJsonLd>;
};

export function JsonLd({ items }: JsonLdProps) {
  const serializedKey = items.map(serializeJsonLd).join('\0');

  useEffect(() => {
    const schemas = serializedKey ? serializedKey.split('\0') : [];
    const scripts = schemas.map((schema) => {
      const script = document.createElement('script');
      script.type = 'application/ld+json';
      script.text = schema;
      document.head.appendChild(script);
      return script;
    });

    return () => {
      scripts.forEach((script) => script.parentElement?.removeChild(script));
    };
  }, [serializedKey]);

  return null;
}
