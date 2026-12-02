export interface It05QueueResponse {
  queue_number: string;
  issued_at?: string;
}

export interface It05TicketResponse extends It05QueueResponse {
  issued_at: string;
}
