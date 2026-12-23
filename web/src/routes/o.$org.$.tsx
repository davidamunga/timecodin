import { createFileRoute } from '@tanstack/react-router'
import { NotFound } from '../components/dead-end'

// The same inside an organization, which keeps its menu.
export const Route = createFileRoute('/o/$org/$')({ component: NotFound })
