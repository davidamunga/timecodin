import { createFileRoute } from '@tanstack/react-router'
import { NotFound } from '../components/dead-end'

// Any address without a page. A page like the others, so that React can take over
// the one the server sent; the router’s own "not found" doesn’t match it.
export const Route = createFileRoute('/$')({ component: NotFound })
