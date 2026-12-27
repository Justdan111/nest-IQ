import { z } from 'zod';

const email = z.string().trim().min(1, 'Enter your email.').pipe(z.email('Enter a valid email, like you@example.com.'));

export const signInSchema = z.object({
  email,
  password: z.string().min(1, 'Enter your password.'),
});

export const signUpSchema = z.object({
  name: z.string().trim().min(1, 'Enter your name.').max(100, 'Use 100 characters or fewer.'),
  email,
  password: z.string().min(8, 'Use at least 8 characters.').max(128, 'Use 128 characters or fewer.'),
  terms: z.boolean().refine((accepted) => accepted, 'Accept the terms to continue.'),
});

export type SignInValues = z.infer<typeof signInSchema>;
export type SignUpValues = z.infer<typeof signUpSchema>;
