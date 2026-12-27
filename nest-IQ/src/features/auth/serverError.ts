import type { FieldValues, Path, UseFormSetError } from 'react-hook-form';
import { ApiError } from '@/src/lib/api';

/** Puts a server error under the input it is about, or above the form. */
export function showServerError<T extends FieldValues>(error: unknown, setError: UseFormSetError<T>, fields: Path<T>[]) {
  const message = error instanceof ApiError ? error.message : 'Something went wrong. Try again.';
  const name = error instanceof ApiError ? (error.code === 'email_taken' ? 'email' : error.field) : undefined;
  const field = fields.find((f) => f === name);
  setError(field ?? 'root', { message }, { shouldFocus: true });
}
