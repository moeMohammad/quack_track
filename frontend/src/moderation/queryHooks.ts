import { useMutation } from '@tanstack/react-query';
import { createReport, type ReportInput } from './api';

export function useCreateReport() {
  return useMutation({
    mutationFn: (input: ReportInput) => createReport(input),
  });
}
