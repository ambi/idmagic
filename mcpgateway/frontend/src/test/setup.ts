import { afterEach } from 'bun:test'
import { cleanup } from '@testing-library/react'

// bun:test には、Testing Library が片付けを自動で登録する仕組みがない。
afterEach(cleanup)
