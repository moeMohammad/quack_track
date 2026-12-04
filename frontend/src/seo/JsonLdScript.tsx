import { useEffect, useId, useMemo } from 'react';
import { serializeJsonLd, type BreadcrumbJsonLd, type JsonLdObject } from './jsonLd';

type JsonLdProps = {
  items: JsonLdObject | BreadcrumbJsonLd | Array<JsonLdObject | BreadcrumbJsonLd>;
};

export function JsonLd({ items }: JsonLdProps) {
  const instanceId = useId();
  const serializedSchemas = useMemo(() => {
    const schemas = Array.isArray(items) ? items : [items];
    return schemas.map((schema) => serializeJsonLd(schema));
  }, [items]);

  const serializedKey = serializedSchemas.join('\0');

  useEffect(() => {
    const schemas = serializedKey ? serializedKey.split('\0') : [];
    const scripts = schemas.map((schema, index) => {
      const script = document.createElement('script');
      script.type = 'application/ld+json';
      script.text = schema;
      script.dataset.quacktrackJsonld = instanceId;
      script.dataset.index = String(index);
      document.head.appendChild(script);
      return script;
    });

    return () => {
      scripts.forEach((script) => script.parentElement?.removeChild(script));
    };
  }, [instanceId, serializedKey]);

  return null;
}
