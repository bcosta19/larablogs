<?php

namespace App\Http\Requests;

use App\Http\Controllers\MailSettingsController;
use Illuminate\Contracts\Validation\ValidationRule;
use Illuminate\Foundation\Http\Attributes\ErrorBag;
use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;

#[ErrorBag('mailSettings')]
class UpdateMailSettingsRequest extends FormRequest
{
    public function authorize(): bool
    {
        return MailSettingsController::available($this);
    }

    /**
     * @return array<string, ValidationRule|array<mixed>|string>
     */
    public function rules(): array
    {
        return [
            'provider' => ['required', Rule::in(['resend'])],
            'api_key' => ['required', 'string', 'max:255'],
            'from_address' => ['required', 'email', 'max:255'],
        ];
    }

    /**
     * The UI translates these keys in every locale.
     *
     * @return array<string, string>
     */
    public function messages(): array
    {
        return [
            'api_key.required' => 'mail.invalid_key',
            'api_key.string' => 'mail.invalid_key',
            'api_key.max' => 'mail.invalid_key',
            'from_address.required' => 'mail.invalid_from',
            'from_address.email' => 'mail.invalid_from',
            'from_address.max' => 'mail.invalid_from',
        ];
    }
}
