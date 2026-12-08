<?php

use Illuminate\Foundation\Inspiring;
use Illuminate\Support\Facades\Artisan;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Facades\Schedule;
use Illuminate\Support\Stringable;

Artisan::command('inspire', function () {
    $this->comment(Inspiring::quote());
})->purpose('Display an inspiring quote');

// Verifica novos artigos nos blogs cadastrados a cada hora. O comando roda em um processo filho
// cuja saída o agendador descarta; os callbacks repassam essa saída para o log do agendador.
Schedule::command('blogs:check')
    ->hourly()
    ->withoutOverlapping(30)
    ->onSuccessWithOutput(fn (Stringable $output) => Log::info('blogs:check concluído.', ['output' => trim((string) $output)]))
    ->onFailureWithOutput(fn (Stringable $output) => Log::error('blogs:check falhou.', ['output' => trim((string) $output)]));
