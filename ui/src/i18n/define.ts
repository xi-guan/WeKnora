// defineMessages makes the three languages of an area carry the same keys
export const defineMessages = <K extends string>(m: { en: Record<K, string>; sv: Record<K, string>; zh: Record<K, string> }) => m
