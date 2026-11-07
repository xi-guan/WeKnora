import DOMPurify from 'dompurify'

// answers can carry raw HTML from the model; data-* attributes stay allowed for quote and citation clicks
export const sanitize = (html: string) => DOMPurify.sanitize(html, { ADD_ATTR: ['target'] })
