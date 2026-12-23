import { createFileRoute, redirect } from '@tanstack/react-router'

// People type this address by hand. Signing up is part of the sign-in page.
export const Route = createFileRoute('/register')({
  beforeLoad: () => {
    throw redirect({ to: '/login', search: { signup: true }, replace: true })
  },
})
