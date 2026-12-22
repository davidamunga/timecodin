import { createLink } from '@tanstack/react-router'
import { ButtonLink, type ButtonLinkProps } from '@/components/base/buttons/button'

/** A link to another page of the app that looks like a button. */
export const RouterButton = createLink(ButtonLink<ButtonLinkProps>)
