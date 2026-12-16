import os

from django.db import connection
from django.http import HttpResponse
from django.views.decorators.csrf import csrf_exempt

from .models import Note


def index(request):
    return HttpResponse(
        f"ci-django {os.environ.get('GREETING', '')} db={connection.vendor} notes={Note.objects.count()} https={request.is_secure()}"
    )


@csrf_exempt
def add(request):
    Note.objects.create(body=request.POST.get("body", "x"))
    return HttpResponse(f"added notes={Note.objects.count()}")
